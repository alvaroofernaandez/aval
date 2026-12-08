package update

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

// fakeClock is the injected clock: only the fakes move it, so a budget is
// asserted without sleeping.
type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

// fakeReleases serves canned tags, a head and assets.
type fakeReleases struct {
	tags   []string
	head   string
	assets map[string][]byte // "tag/name" -> bytes
	err    error
	calls  int
	clock  *fakeClock
	cost   time.Duration // what each call adds to the clock
	last   context.Context
}

func (f *fakeReleases) tick(ctx context.Context) error {
	f.calls++
	f.last = ctx
	if f.clock != nil {
		f.clock.advance(f.cost)
	}
	return f.err
}

func (f *fakeReleases) Tags(ctx context.Context) ([]string, error) {
	return f.tags, f.tick(ctx)
}

func (f *fakeReleases) Head(ctx context.Context, _ string) (string, error) {
	return f.head, f.tick(ctx)
}

func (f *fakeReleases) Download(ctx context.Context, tag, name string) ([]byte, error) {
	if err := f.tick(ctx); err != nil {
		return nil, err
	}
	b, ok := f.assets[tag+"/"+name]
	if !ok {
		return nil, errors.New("404")
	}
	return b, nil
}

func TestCheckStablePicksHighestSemanticTag(t *testing.T) {
	rel := &fakeReleases{tags: []string{"v0.2.0", "v0.10.0", "v0.9.1", "v0.11.0-rc.1", "nightly", "v0.10.0-beta.2"}}
	e := &Engine{Releases: rel, Current: Current{Version: "0.9.0"}}
	got, err := e.Check(context.Background(), Stable)
	if err != nil {
		t.Fatal(err)
	}
	if got.Tag != "v0.10.0" || got.Version != "0.10.0" || !got.Newer {
		t.Fatalf("stable resolved to %+v, want v0.10.0 newer", got)
	}
}

func TestCheckStableNotNewerWhenCurrent(t *testing.T) {
	rel := &fakeReleases{tags: []string{"v0.9.0", "v0.8.0"}}
	e := &Engine{Releases: rel, Current: Current{Version: "0.9.0"}}
	got, err := e.Check(context.Background(), Stable)
	if err != nil {
		t.Fatal(err)
	}
	if got.Newer || got.Tag != "v0.9.0" {
		t.Fatalf("got %+v, want v0.9.0 not newer", got)
	}
}

func TestCheckStableWithoutStableTag(t *testing.T) {
	rel := &fakeReleases{tags: []string{"v1.0.0-rc.1", "junk"}}
	e := &Engine{Releases: rel, Current: Current{Version: "0.9.0"}}
	if _, err := e.Check(context.Background(), Stable); !errors.Is(err, ErrNoStableRelease) {
		t.Fatalf("err = %v, want ErrNoStableRelease", err)
	}
}

func TestCheckMainTracksTheHead(t *testing.T) {
	rel := &fakeReleases{head: "9f8e7d6c5b4a", tags: []string{"v9.9.9"}}
	e := &Engine{Releases: rel, Current: Current{Version: "0.9.0", Commit: "1a2b3c4"}}
	got, err := e.Check(context.Background(), Main)
	if err != nil {
		t.Fatal(err)
	}
	if got.Commit != "9f8e7d6c5b4a" || !got.Newer || got.Tag != "" {
		t.Fatalf("main resolved to %+v, want the head and no tag", got)
	}

	e.Current.Commit = "9f8e7d6"
	got, _ = e.Check(context.Background(), Main)
	if got.Newer {
		t.Fatalf("a build already at the head is not behind: %+v", got)
	}
}

func TestParseChannel(t *testing.T) {
	for in, want := range map[string]Channel{"": Stable, "stable": Stable, "main": Main} {
		if got, err := ParseChannel(in); err != nil || got != want {
			t.Errorf("ParseChannel(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ParseChannel("nightly"); !errors.Is(err, ErrUnknownChannel) {
		t.Fatalf("err = %v, want ErrUnknownChannel", err)
	}
}

// With no network the check fails once, with a clear error, inside the 100 ms
// budget: no retry, no backoff. The clock only moves when a fake is called.
func TestCheckOfflineIsOneClearFastError(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1_700_000_000, 0)}
	rel := &fakeReleases{
		err:   &net.DNSError{Err: "no such host", Name: "api.github.com", IsNotFound: true},
		clock: clock, cost: 5 * time.Millisecond,
	}
	e := &Engine{Releases: rel, Current: Current{Version: "0.9.0"}, Now: clock.Now}
	start := clock.Now()
	_, err := e.Check(context.Background(), Stable)
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("err = %v, want ErrOffline", err)
	}
	if took := clock.Now().Sub(start); took >= 100*time.Millisecond {
		t.Fatalf("offline check took %v on the fake clock, want < 100ms", took)
	}
	if rel.calls != 1 {
		t.Fatalf("offline check called the server %d times, want 1", rel.calls)
	}
}

// A reachable server is bounded by the 2 s budget, measured from the clock.
func TestCheckCarriesTheTwoSecondDeadline(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1_700_000_000, 0)}
	rel := &fakeReleases{tags: []string{"v0.9.0"}}
	e := &Engine{Releases: rel, Current: Current{Version: "0.9.0"}, Now: clock.Now}
	if _, err := e.Check(context.Background(), Stable); err != nil {
		t.Fatal(err)
	}
	if rel.last == nil {
		t.Fatal("the server was never asked")
	}
	dl, ok := rel.last.Deadline()
	if !ok || !dl.Equal(clock.Now().Add(CheckBudget)) {
		t.Fatalf("deadline = %v (set %v), want clock+%v", dl, ok, CheckBudget)
	}
}
