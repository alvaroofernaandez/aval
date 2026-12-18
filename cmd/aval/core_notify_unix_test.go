//go:build unix

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/usage"
	"github.com/alvaroofernaandez/aval/internal/core/agentstate"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/notify"
)

// ran records what an adapter started and wrote; nothing real ever runs.
type ran struct {
	argv      [][]string
	deadlines []time.Duration
	osc       []string
}

func (r *ran) run(ctx context.Context, argv, _ []string) error {
	r.argv = append(r.argv, argv)
	if d, ok := ctx.Deadline(); ok {
		r.deadlines = append(r.deadlines, time.Until(d))
	}
	return nil
}

func (r *ran) tty(seq string) error { r.osc = append(r.osc, seq); return nil }

func have(names ...string) func(string) (string, error) {
	return func(n string) (string, error) {
		if slices.Contains(names, n) {
			return "/bin/" + n, nil
		}
		return "", exec.ErrNotFound
	}
}

func adapter(r *ran, name string, p notify.Platform) notifyAdapter {
	return notifyAdapter{name: name, platform: p, run: r.run, tty: r.tty}
}

func TestAdaptersShowAndPlayWithinTheTimeout(t *testing.T) {
	for _, tc := range []struct {
		name     string
		p        notify.Platform
		notify   string
		sound    string
		soundArg string
	}{
		{"macos", notify.Platform{GOOS: "darwin", LookPath: have("osascript", "afplay")}, "osascript", "afplay", "/System/Library/Sounds/Ping.aiff"},
		{"linux", notify.Platform{GOOS: "linux", LookPath: have("notify-send", "canberra-gtk-play")}, "notify-send", "canberra-gtk-play", "Ping"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var r ran
			a := adapter(&r, tc.name, tc.p)
			if err := a.Notify("t1 is waiting"); err != nil {
				t.Fatal(err)
			}
			if err := a.Play("Ping"); err != nil {
				t.Fatal(err)
			}
			if len(r.argv) != 2 || r.argv[0][0] != tc.notify || r.argv[1][0] != tc.sound || !slices.Contains(r.argv[1], tc.soundArg) {
				t.Errorf("started %q, want %s then %s with %s", r.argv, tc.notify, tc.sound, tc.soundArg)
			}
			for _, d := range r.deadlines {
				if d <= 0 || d > agentstate.Timeout {
					t.Errorf("deadline %v, want within %v", d, agentstate.Timeout)
				}
			}
			if len(r.deadlines) != 2 {
				t.Errorf("%d processes had a deadline, want 2", len(r.deadlines))
			}
		})
	}
}

func TestOSCAdapterWritesTheSequenceToTheTerminal(t *testing.T) {
	var r ran
	a := adapter(&r, "osc", notify.Platform{TTY: true})
	if err := a.Notify("t1 is waiting"); err != nil {
		t.Fatal(err)
	}
	if err := a.Play("Ping"); err != nil {
		t.Fatal(err)
	}
	want := []string{"\x1b]9;aval: t1 is waiting\x1b\\", "\a"}
	if !slices.Equal(r.osc, want) {
		t.Errorf("wrote %q, want %q", r.osc, want)
	}
}

func TestAdaptersDegradeWithoutAnError(t *testing.T) {
	for _, name := range []string{"macos", "linux", "osc"} {
		var r ran
		a := adapter(&r, name, notify.Platform{GOOS: map[string]string{"macos": "darwin", "linux": "linux"}[name], LookPath: have()})
		if err := errors.Join(a.Notify("x"), a.Play("Ping")); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if len(r.argv)+len(r.osc) != 0 {
			t.Errorf("%s: ran %q %q with nothing available", name, r.argv, r.osc)
		}
	}
}

func TestTheCoreNotifierUsesTheFirstAdapterThatCanReach(t *testing.T) {
	var none, linux ran
	n := coreNotifier{[]notifyAdapter{
		adapter(&none, "macos", notify.Platform{GOOS: "darwin", LookPath: have()}),
		adapter(&linux, "linux", notify.Platform{GOOS: "linux", LookPath: have("notify-send")}),
	}}
	if err := n.Notify("x"); err != nil {
		t.Fatal(err)
	}
	if len(none.argv) != 0 || len(linux.argv) != 1 {
		t.Errorf("macos ran %q, linux ran %q", none.argv, linux.argv)
	}
}

func TestSpendSinceSumsTheTerminalsEntries(t *testing.T) {
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	e := func(cwd string, when time.Time) usage.Entry {
		return usage.Entry{Time: when, Source: "claude", Project: cwd, Model: "claude-sonnet-4-5", Tokens: usage.Tokens{Input: 1_000_000}}
	}
	entries := []usage.Entry{e("/work", at), e("/work", at.Add(time.Hour)), e("/work", at.Add(-time.Hour)), e("/other", at)}
	one, _ := spendSince(entries[:1], "/work", at)
	got, ok := spendSince(entries, "/work", at)
	if !ok || one <= 0 || got != 2*one {
		t.Errorf("spend = %v, %v; one entry costs %v, want twice that", got, ok, one)
	}
	if _, ok := spendSince(entries, "/nowhere", at); ok {
		t.Error("spend reported for a cwd with no entries")
	}
}

func TestLoadNotifyConfig(t *testing.T) {
	dir := t.TempDir()
	env := func(k string) string { return map[string]string{"XDG_CONFIG_HOME": dir}[k] }
	got, err := loadNotifyConfig(env, "/nohome")
	if err != nil || got != agentstate.DefaultConfig() {
		t.Fatalf("missing file: %+v, %v; want the default and no error", got, err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "aval"), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "aval", "notify.toml")
	if err := os.WriteFile(path, []byte("[sound]\nenabled = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err = loadNotifyConfig(env, "/nohome"); err != nil || !got.Sound {
		t.Errorf("valid file: %+v, %v; want sound on", got, err)
	}
	if err := os.WriteFile(path, []byte("[sound]\nvolume = 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var ke *agentstate.KeyError
	if _, err = loadNotifyConfig(env, "/nohome"); !errors.As(err, &ke) || ke.Key != "sound.volume" {
		t.Errorf("invalid file: %v, want a KeyError for sound.volume", err)
	}
}

func TestSpendCacheNeverWaitsForTheRead(t *testing.T) {
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	release := make(chan struct{})
	reads := 0
	c := &spendCache{now: func() time.Time { return at }, read: func() ([]usage.Entry, error) {
		reads++
		<-release
		return []usage.Entry{{Time: at, Source: "claude", Project: "/work", Model: "claude-sonnet-4-5", Tokens: usage.Tokens{Input: 1_000_000}}}, nil
	}}
	if _, ok := c.spend("/work", at); ok {
		t.Error("spend known before anything was read")
	}
	close(release)
	c.wg.Wait()
	if usd, ok := c.spend("/work", at); !ok || usd <= 0 {
		t.Errorf("spend after the read = %v, %v", usd, ok)
	}
	c.wg.Wait()
	if reads != 1 {
		t.Errorf("%d reads, want 1: a fresh read is served from the cache", reads)
	}
}

func TestShippedNotifyTomlIsValidAndSilent(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "config", "aval", "notify.toml"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c, err := agentstate.ParseConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	if c != agentstate.DefaultConfig() || c.Sound {
		t.Errorf("shipped config = %+v, want the default with no sound", c)
	}
}

func TestSavedNotifyConfigLoadsBackAfterARestart(t *testing.T) {
	dir := t.TempDir()
	env := func(k string) string { return map[string]string{"XDG_CONFIG_HOME": dir}[k] }
	want, err := agentstate.NewConfig(true, "Hero", "Glass", "22:00", "08:00")
	if err != nil {
		t.Fatal(err)
	}
	path := notifyConfigPath(env, "/nohome")
	if err := saveNotifyConfig(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := loadNotifyConfig(env, "/nohome")
	if err != nil || got != want {
		t.Fatalf("loaded after save = %+v, %v; want %+v", got, err, want)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("a new notify.toml has mode %v (%v), want 0600", fi.Mode().Perm(), err)
	}
}
