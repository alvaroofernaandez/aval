//go:build unix || windows

package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/usage"
	"github.com/alvaroofernaandez/aval/internal/core/agentstate"
	"github.com/alvaroofernaandez/aval/internal/core/backup"
	"github.com/alvaroofernaandez/aval/internal/core/config"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/notify"
)

// notifyAdapter is one way to reach the person on this machine: it shows a
// notification and plays a sound, and does neither, without an error, when
// its tool is not there. Its processes run under agentstate.Timeout. The
// notification itself is notify.Plan's: osascript on macOS, notify-send (the
// D-Bus front end) on Linux, an OSC 9 sequence for the terminal.
type notifyAdapter struct {
	name     string // macos, linux or osc
	platform notify.Platform
	run      func(ctx context.Context, argv, env []string) error
	tty      func(seq string) error
}

func (a notifyAdapter) plan(text string) notify.Delivery { return notify.Plan(a.platform, text) }

// sound is how to play the sound called name; zero when this adapter cannot.
// name is validated by agentstate.ParseConfig: no path separator, no dash first.
func (a notifyAdapter) sound(name string) notify.Delivery {
	has := func(tool string) bool { _, err := a.platform.LookPath(tool); return err == nil }
	switch {
	case a.platform.GOOS == "darwin" && has("afplay"):
		return notify.Delivery{Argv: []string{"afplay", "/System/Library/Sounds/" + name + ".aiff"}}
	case a.platform.GOOS == "linux" && has("canberra-gtk-play"):
		return notify.Delivery{Argv: []string{"canberra-gtk-play", "-i", name}}
	case a.platform.TTY:
		return notify.Delivery{OSC: "\a"}
	}
	return notify.Delivery{}
}

func (a notifyAdapter) deliver(d notify.Delivery) error {
	switch {
	case len(d.Argv) > 0:
		ctx, cancel := context.WithTimeout(context.Background(), agentstate.Timeout)
		defer cancel()
		return a.run(ctx, d.Argv, d.Env)
	case d.OSC != "":
		return a.tty(d.OSC)
	}
	return nil
}

func reaches(d notify.Delivery) bool { return len(d.Argv) > 0 || d.OSC != "" }

// Notify shows text, or does nothing when this adapter has no way to.
func (a notifyAdapter) Notify(text string) error { return a.deliver(a.plan(text)) }

// Play plays the sound called name, or does nothing when it cannot.
func (a notifyAdapter) Play(name string) error { return a.deliver(a.sound(name)) }

// coreNotifier is the notifier and the sounder of aval core: the first
// adapter that can reach the person. With none, it does nothing.
type coreNotifier struct{ adapters []notifyAdapter }

func (n coreNotifier) Notify(text string) error {
	for _, a := range n.adapters {
		if reaches(a.plan(text)) {
			return a.Notify(text)
		}
	}
	return nil
}

func (n coreNotifier) Play(name string) error {
	for _, a := range n.adapters {
		if reaches(a.sound(name)) {
			return a.Play(name)
		}
	}
	return nil
}

var _ agentstate.Sounder = coreNotifier{}

// newCoreNotifier is macos, then linux, then osc, over this machine's tools.
func newCoreNotifier(getenv func(string) string) coreNotifier {
	base := notifyPlatform(getenv)
	tty := base.TTY
	mac, linux := base, base
	mac.GOOS, mac.TTY = "darwin", false
	linux.GOOS, linux.TTY = "linux", false
	osc := notify.Platform{TTY: tty, LookPath: base.LookPath}
	if base.GOOS != "darwin" {
		mac.GOOS = "" // not this machine: it reaches nothing
	}
	if base.GOOS != "linux" {
		linux.GOOS = ""
	}
	return coreNotifier{[]notifyAdapter{
		{"macos", mac, notifyRun, notifyTTY},
		{"linux", linux, notifyRun, notifyTTY},
		{"osc", osc, notifyRun, notifyTTY},
	}}
}

// loadNotifyConfig reads notify.toml from aval's config directory. A missing
// file is the default config; an invalid one is a *agentstate.KeyError.
func loadNotifyConfig(getenv func(string) string, home string) (agentstate.Config, error) {
	f, err := os.Open(notifyConfigPath(getenv, home))
	if errors.Is(err, fs.ErrNotExist) {
		return agentstate.DefaultConfig(), nil
	}
	if err != nil {
		return agentstate.Config{}, err
	}
	defer f.Close()
	return agentstate.ParseConfig(f)
}

// notifyConfigPath is notify.toml beside aval's config file.
func notifyConfigPath(getenv func(string) string, home string) string {
	return filepath.Join(filepath.Dir(config.Path(getenv, home, runtime.GOOS)), "notify.toml")
}

// saveNotifyConfig replaces notify.toml with c, atomically; a new file is
// private to the user, an existing one keeps its mode. Comments are not kept.
func saveNotifyConfig(path string, c agentstate.Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return backup.WriteFileAtomic(path, agentstate.Format(c), 0o600)
}

// spendCacheTTL is how long the transcripts read for spend serve the lookups
// that follow. Reading them all takes seconds on a busy machine, so a lookup
// never waits for it: it answers from what was read last and starts a read
// when that is stale.
const spendCacheTTL = 30 * time.Second

// spendCache answers spend lookups from the transcripts of the last read.
type spendCache struct {
	read func() ([]usage.Entry, error)
	now  func() time.Time

	mu      sync.Mutex
	entries []usage.Entry
	at      time.Time
	loading bool
	wg      sync.WaitGroup // the reads in flight; tests wait on it
}

// spend is the session spend of cwd since the given time, false while nothing
// has been read yet.
func (c *spendCache) spend(cwd string, since time.Time) (float64, bool) {
	c.mu.Lock()
	entries := c.entries
	if !c.loading && (c.at.IsZero() || c.now().Sub(c.at) > spendCacheTTL) {
		c.loading = true
		c.wg.Add(1)
		go c.refresh()
	}
	c.mu.Unlock()
	if entries == nil {
		return 0, false
	}
	return spendSince(entries, cwd, since)
}

func (c *spendCache) refresh() {
	defer c.wg.Done()
	entries, err := c.read()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loading = false
	c.at = c.now() // a failed read is retried after the TTL, not at every lookup
	if err == nil {
		c.entries = entries
	}
}

// coreSpend is api.Options.Spend over the transcripts `aval usage` reads. It
// starts reading them at once.
func coreSpend(getenv func(string) string, home string) func(string, time.Time) (float64, bool) {
	c := &spendCache{now: time.Now, read: func() ([]usage.Entry, error) {
		corpus, err := usage.Read(usage.Roots(getenv, home))
		return corpus.Entries, err
	}}
	c.spend("", time.Time{})
	return c.spend
}

// spendSince is the session spend, in USD, of the entries of cwd from since
// on; false when none is priced.
func spendSince(entries []usage.Entry, cwd string, since time.Time) (float64, bool) {
	var mine []usage.Entry
	for _, e := range entries {
		if e.Project == cwd && !e.Time.Before(since) {
			mine = append(mine, e)
		}
	}
	row := usage.Sum(usage.Aggregate(mine, usage.ByProject, time.UTC))
	return row.Cost.Dollars(), row.Messages > row.Unpriced
}
