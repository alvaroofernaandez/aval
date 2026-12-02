package donegate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

type fakeGit struct {
	head    string
	dirty   map[string]string
	since   []string
	sinceAt string
}

func (g *fakeGit) Head(string) (string, error)             { return g.head, nil }
func (g *fakeGit) Dirty(string) (map[string]string, error) { return g.dirty, nil }
func (g *fakeGit) Since(_, rev string) ([]string, error)   { g.sinceAt = rev; return g.since, nil }

type fakeRunner struct {
	ran  [][]string
	res  map[string]Result // keyed by argv[1]: vet, test
	cost time.Duration     // fake time each run consumes
	now  *time.Time
	err  error
}

func (r *fakeRunner) Run(_ context.Context, _ string, argv []string) (Result, error) {
	r.ran = append(r.ran, argv)
	if r.now != nil {
		*r.now = r.now.Add(r.cost)
	}
	if r.err != nil {
		return Result{}, r.err
	}
	if res, ok := r.res[argv[1]]; ok {
		return res, nil
	}
	return Result{OK: true}, nil
}

func goRepo() fakeRepo { return fakeRepo{"go.mod": "module x", "internal/a": ""} }

func setup(t *testing.T) (Options, *fakeGit, *fakeRunner, *time.Time) {
	t.Helper()
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	g := &fakeGit{head: "h0", dirty: map[string]string{}}
	r := &fakeRunner{now: &clock, res: map[string]Result{}}
	return Options{Dir: "/w", Cache: t.TempDir(), Budget: 90 * time.Second, MaxLines: 40,
		Now: func() time.Time { return clock }, Git: g, Runner: r, Repo: goRepo()}, g, r, &clock
}

func stop(t *testing.T, opt Options, in string) string {
	t.Helper()
	var out bytes.Buffer
	Run(strings.NewReader(in), &out, opt)
	return out.String()
}

const stopIn = `{"session_id":"s1","stop_hook_active":false}`

func TestNoCodeChangeRunsNothingAndPrintsNothing(t *testing.T) {
	opt, g, r, _ := setup(t)
	g.dirty = map[string]string{"README.md": "x", "package.json": "y"}
	if out := stop(t, opt, stopIn); out != "" || len(r.ran) != 0 {
		t.Fatalf("out=%q ran=%v", out, r.ran)
	}
}

func TestStopHookActiveNeverBlocks(t *testing.T) {
	opt, g, r, _ := setup(t)
	g.dirty = map[string]string{"internal/a/a.go": "x"}
	r.res["test"] = Result{Output: "--- FAIL: TestX", OK: false}
	if out := stop(t, opt, `{"session_id":"s1","stop_hook_active":true}`); out != "" || len(r.ran) != 0 {
		t.Fatalf("out=%q ran=%v", out, r.ran)
	}
}

func TestFailingTestBlocksAndNamesTheTest(t *testing.T) {
	opt, g, r, _ := setup(t)
	g.dirty = map[string]string{"internal/a/a.go": "x"}
	r.res["test"] = Result{Output: "ok  \tx/b\n--- FAIL: TestWidget (0.00s)\n    a_test.go:12: got 1 want 2\nFAIL\nFAIL\tx/internal/a\t0.1s\n", OK: false}
	out := stop(t, opt, stopIn)
	var v struct{ Decision, Reason string }
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("not JSON: %q", out)
	}
	if v.Decision != "block" || !strings.Contains(v.Reason, "TestWidget") || !strings.Contains(v.Reason, "go test ./internal/a") {
		t.Fatalf("decision=%q reason=%q", v.Decision, v.Reason)
	}
}

func TestPassingChecksPrintNothing(t *testing.T) {
	opt, g, r, _ := setup(t)
	g.dirty = map[string]string{"internal/a/a.go": "x"}
	if out := stop(t, opt, stopIn); out != "" {
		t.Fatalf("out=%q", out)
	}
	if len(r.ran) != 2 || strings.Join(r.ran[1], " ") != "go test ./internal/a" {
		t.Fatalf("ran %v, want vet then test of the one package", r.ran)
	}
}

func TestNothingDetectedDoesNotBlock(t *testing.T) {
	opt, g, r, _ := setup(t)
	opt.Repo = fakeRepo{}
	g.dirty = map[string]string{"internal/a/a.go": "x"}
	if out := stop(t, opt, stopIn); out != "" || len(r.ran) != 0 {
		t.Fatalf("out=%q ran=%v", out, r.ran)
	}
}

func TestMissingToolIsSkippedNotBlocked(t *testing.T) {
	opt, g, r, _ := setup(t)
	g.dirty = map[string]string{"internal/a/a.go": "x"}
	r.err = ErrNotInstalled
	if out := stop(t, opt, stopIn); out != "" {
		t.Fatalf("out=%q", out)
	}
}

func TestBudgetExceededWarnsAndDoesNotBlock(t *testing.T) {
	opt, g, r, _ := setup(t)
	g.dirty = map[string]string{"internal/a/a.go": "x"}
	r.cost = 100 * time.Second // the first command eats the whole budget
	out := stop(t, opt, stopIn)
	var v struct{ Decision, Reason, SystemMessage string }
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("not JSON: %q", out)
	}
	if v.Decision != "" || !strings.Contains(v.SystemMessage, "partial") {
		t.Fatalf("want a partial warning and no block, got %+v", v)
	}
	if len(r.ran) != 1 {
		t.Fatalf("ran %d commands after the budget was gone: %v", len(r.ran), r.ran)
	}
}

func TestTimeoutOfARunCountsAsPartial(t *testing.T) {
	opt, g, r, _ := setup(t)
	g.dirty = map[string]string{"internal/a/a.go": "x"}
	r.err = context.DeadlineExceeded
	if out := stop(t, opt, stopIn); !strings.Contains(out, "partial") || strings.Contains(out, `"decision"`) {
		t.Fatalf("out=%q", out)
	}
}

func TestReasonIsTruncated(t *testing.T) {
	opt, g, r, _ := setup(t)
	opt.MaxLines = 5
	g.dirty = map[string]string{"internal/a/a.go": "x"}
	var b strings.Builder
	for i := 0; i < 50; i++ {
		b.WriteString("--- FAIL: TestN" + string(rune('A'+i%26)) + "\n")
	}
	r.res["test"] = Result{Output: b.String(), OK: false}
	var v struct{ Reason string }
	_ = json.Unmarshal([]byte(stop(t, opt, stopIn)), &v)
	if n := strings.Count(v.Reason, "\n") + 1; n > 8 {
		t.Fatalf("reason has %d lines for MaxLines 5:\n%s", n, v.Reason)
	}
	if !strings.Contains(v.Reason, "more") {
		t.Fatalf("a cut reason must say it was cut:\n%s", v.Reason)
	}
}

func TestOnlyWhatChangedSinceTheMarkerCounts(t *testing.T) {
	opt, g, r, _ := setup(t)
	g.dirty = map[string]string{"internal/a/old.go": "same", "internal/a/new.go": "v1"}
	Mark(strings.NewReader(`{"session_id":"s1"}`), opt)
	g.dirty = map[string]string{"internal/a/old.go": "same", "internal/a/new.go": "v2"}
	g.since = nil
	g.head = "h1"
	stop(t, opt, stopIn)
	if g.sinceAt != "h0" {
		t.Errorf("commits are counted from the marker's HEAD, got %q", g.sinceAt)
	}
	if len(r.ran) != 2 {
		t.Fatalf("ran %v", r.ran)
	}

	// Nothing differs from the marker: nothing runs.
	opt2, g2, r2, _ := setup(t)
	g2.dirty = map[string]string{"internal/a/old.go": "same"}
	Mark(strings.NewReader(`{"session_id":"s1"}`), opt2)
	stop(t, opt2, stopIn)
	if len(r2.ran) != 0 {
		t.Fatalf("a file untouched this turn must not trigger the gate: %v", r2.ran)
	}
}

func TestCommitsMadeInTheTurnCount(t *testing.T) {
	opt, g, r, _ := setup(t)
	Mark(strings.NewReader(`{"session_id":"s1"}`), opt)
	g.head, g.since = "h1", []string{"internal/a/a.go", "README.md"}
	stop(t, opt, stopIn)
	if len(r.ran) != 2 {
		t.Fatalf("a committed code change must be checked: %v", r.ran)
	}
}

func TestGitFailureFailsOpen(t *testing.T) {
	opt, _, r, _ := setup(t)
	opt.Git = brokenGit{}
	if out := stop(t, opt, stopIn); out != "" || len(r.ran) != 0 {
		t.Fatalf("out=%q ran=%v", out, r.ran)
	}
}

type brokenGit struct{}

func (brokenGit) Head(string) (string, error)             { return "", errors.New("no git") }
func (brokenGit) Dirty(string) (map[string]string, error) { return nil, errors.New("no git") }
func (brokenGit) Since(string, string) ([]string, error)  { return nil, errors.New("no git") }

func BenchmarkNoCodeChangePath(b *testing.B) {
	opt := Options{Dir: "/w", Cache: b.TempDir(), Budget: time.Second, MaxLines: 10, Now: time.Now,
		Git: &fakeGit{dirty: map[string]string{"README.md": "x"}}, Runner: &fakeRunner{}, Repo: goRepo()}
	for range b.N {
		var out bytes.Buffer
		Run(strings.NewReader(stopIn), &out, opt)
	}
}

// Outside a repository the real git adapter answers without starting git: the
// Stop hook's no-op path spawns nothing (ADR 0007).
func TestSystemGitOutsideARepoStartsNothing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", "")
	if _, err := (SystemGit{}).Head(dir); !errors.Is(err, ErrNotRepo) {
		t.Fatalf("Head: err = %v, want ErrNotRepo", err)
	}
	if _, err := (SystemGit{}).Dirty(dir); !errors.Is(err, ErrNotRepo) {
		t.Fatalf("Dirty: err = %v, want ErrNotRepo", err)
	}
}
