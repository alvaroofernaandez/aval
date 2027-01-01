//go:build unix || windows

package main

import (
	"cmp"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/guard"
	"github.com/alvaroofernaandez/aval/internal/agent/history"
	"github.com/alvaroofernaandez/aval/internal/agent/lessons"
	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/backup"
	"github.com/alvaroofernaandez/aval/internal/core/config"
	"github.com/alvaroofernaandez/aval/internal/core/doctor"
	"github.com/alvaroofernaandez/aval/internal/core/secrets"
	"github.com/alvaroofernaandez/aval/internal/core/update"
	"github.com/alvaroofernaandez/aval/internal/devmode"
	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/facts"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

// coreHub is the sources of core's hub reads, the same reads the CLI makes:
// `aval guard`, `aval secrets list`, `aval relay status --json` and
// `aval doctor --json`, `aval notes`, `aval lesson list` and
// `aval restore --list` and `aval dev ls`. store is the keychain, taken at each call.
func coreHub(c cmdIO, home string, store func() secrets.Store) api.Hub {
	backups := &backupsCache{}
	sessions := &historyCache{}
	return api.Hub{
		GuardLevels:    func(cwd string) api.GuardLevels { return hubGuardLevels(c, home, cwd) },
		GuardWhy:       func(cwd, command string) api.GuardWhy { return hubGuardWhy(c, home, cwd, command) },
		SecretNames:    func() ([]string, error) { return store().List() },
		SecretManifest: func(cwd string) ([]secrets.Entry, error) { return secrets.LoadManifest(secrets.ProjectRoot(cwd)) },
		SecretUses:     func() ([]secrets.Use, error) { return secrets.ReadUses(secretsLogPath(c.env, home), math.MaxInt) },
		SecretRefs:     func(cwd string) ([]secrets.Need, error) { return secrets.Refs(secrets.ProjectRoot(cwd)) },
		RelayNoteSet:   func(on bool) (string, error) { return relayNoteSet(c, on) },
		DokployTarget: func(cwd string) (secrets.DokployTarget, error) {
			return secrets.LoadDokployTarget(dokployTargetsPath(c.env, home), secrets.ProjectRoot(cwd))
		},
		RelayStatus: func(cwd string) (json.RawMessage, error) {
			root := ""
			if cwd != "" {
				root = relayRootOf(cwd)
			}
			st, err := readRelayStatus(c, root)
			if err != nil {
				return nil, err
			}
			b, err := json.Marshal(st)
			if err != nil || cwd != "" {
				return b, err
			}
			var m map[string]json.RawMessage // repo and paused belong to a project
			if err := json.Unmarshal(b, &m); err != nil {
				return nil, err
			}
			delete(m, "repo")
			delete(m, "paused")
			return json.Marshal(m)
		},
		RelayLog: func(cwd string) (json.RawMessage, error) { return hubRelayLog(c, cwd) },
		Doctor: func() ([]doctor.Result, error) {
			repo, err := resolveRepoWith("", c.env)
			if err != nil {
				return nil, err
			}
			return doctor.Run(doctorOptions(repo, home)), nil
		},
		Notes:     hubNotes,
		Lessons:   func() []api.Lesson { return hubLessons(lessonsOptions(c.env).Dir) },
		Backups:   func() ([]api.Backup, error) { return backups.list(home) },
		Sandboxes: func() ([]api.Sandbox, error) { return hubSandboxes(c.env, home) },
		Update: func(current string) (string, time.Time) {
			us, _, _ := resolveUI(uiFlags{}, c.env, config.Path(c.env, home, runtime.GOOS))
			return update.CachedWith(current, us.UpdateCheck).Latest, update.LastCheck()
		},
		Hooks:   func(cwd string) []api.Hook { return hubHooks(home, cwd) },
		History: func(p api.HistoryParams) api.History { return sessions.search(c, home, p) },
	}
}

// hubGuardLevels is guard.levels: the levels the guard hook reads from cwd.
func hubGuardLevels(c cmdIO, home, cwd string) api.GuardLevels {
	st := guard.Status(cwd, guard.RunOptions{Home: home, Getenv: c.env, ReadFile: os.ReadFile, Exists: exists})
	out := api.GuardLevels{Preset: st.Preset, Allowed: st.Allowed, Last: lastDeny(c.env, home)}
	for _, l := range st.Rules {
		out.Rules = append(out.Rules, api.GuardRule{Rule: l.Rule, Level: l.Level, Layer: l.Layer})
	}
	for _, p := range st.Protected {
		out.Protected = append(out.Protected, api.GuardProtected{Glob: p.Glob, Layer: p.Layer})
	}
	return out
}

// hubGuardWhy is guard.why: the verdict the guard hook gives command from cwd.
func hubGuardWhy(c cmdIO, home, cwd, command string) api.GuardWhy {
	e, ok := guard.Explain(command, cwd, guard.RunOptions{Home: home, Getenv: c.env, ReadFile: os.ReadFile, Exists: exists})
	if !ok {
		return api.GuardWhy{Decision: guard.LevelAllow}
	}
	// Explain also sets Allowed for a rule whose level is allow: only the allow-list counts here.
	out := api.GuardWhy{Decision: e.Level, Rule: e.Rule, Level: e.Level, Layer: e.Layer, Allowed: e.Allowed && e.Level != guard.LevelAllow}
	if e.Allowed {
		out.Decision = guard.LevelAllow
	}
	return out
}

// hubHooks reads the hooks Claude Code merges: the user's settings, then the
// project and local settings of the repository holding cwd. A missing or
// unreadable file adds nothing; `aval doctor` reports a broken one.
func hubHooks(home, cwd string) []api.Hook {
	files := [][2]string{{"user", filepath.Join(home, ".claude", "settings.json")}}
	if root := facts.Root(cwd); cwd != "" && root != "" {
		files = append(files,
			[2]string{"project", filepath.Join(root, ".claude", "settings.json")},
			[2]string{"local", filepath.Join(root, ".claude", "settings.local.json")})
	}
	var out []api.Hook
	for _, f := range files {
		cfg, err := agentcfg.LoadSettings(f[1])
		if err != nil {
			continue
		}
		for _, g := range cfg.Hooks {
			for _, h := range g.Handlers {
				out = append(out, api.Hook{Event: g.Event, Matcher: g.Matcher, Type: h.Type, Command: h.Command, Source: f[0]})
			}
		}
	}
	return out
}

// hubNotes reads the notes of the repository holding cwd, as `aval notes`.
func hubNotes(cwd string) ([]api.Note, bool) {
	root := facts.Root(cwd)
	if root == "" {
		return nil, false
	}
	ns, _ := readNotes(root)
	out := make([]api.Note, 0, len(ns))
	for _, n := range ns {
		out = append(out, api.Note{Date: n.Date.Format(time.DateOnly), Kind: n.Kind, Text: n.Text, Evidence: n.Evidence})
	}
	return out, true
}

// hubLessons loads the lessons of dir, as `aval lesson list`.
func hubLessons(dir string) []api.Lesson {
	var out []api.Lesson
	for _, l := range lessons.Load(dir) {
		out = append(out, api.Lesson{Name: l.Name, Paths: nonNil(l.Paths), Commands: nonNil(l.CommandSrc), Body: l.Body})
	}
	return out
}

// backupsCache keeps the size and paths of each committed run: a committed run
// never changes, so backups.ls reads its manifest and walks its copies once.
type backupsCache struct {
	mu   sync.Mutex
	runs map[string]api.Backup
}

// list lists the backup runs under home, as `aval restore --list`, with the
// size and paths of each run whose manifest reads.
func (c *backupsCache) list(home string) ([]api.Backup, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	store := backup.NewStore(home)
	runs, err := store.List()
	out := make([]api.Backup, 0, len(runs))
	kept := make(map[string]api.Backup, len(runs))
	for _, r := range runs {
		b := api.Backup{ID: r.ID, Time: r.Time, Entries: r.Entries, Pinned: r.Pinned, Failed: r.Failed, Pending: r.Pending, Legacy: r.Legacy, Reason: r.Reason, Origin: r.Origin}
		seen, done := c.runs[r.ID]
		if done {
			b.Size, b.Paths = seen.Size, seen.Paths
		} else if entries, err := store.Load(r); err == nil {
			b.Size = backup.SavedBytes(r, entries)
			for _, e := range entries {
				b.Paths = append(b.Paths, e.Path)
			}
			done = true
		}
		// A failed read is tried again: Legacy also marks an unreadable manifest.
		if !r.Pending && done {
			kept[r.ID] = b
		}
		out = append(out, b)
	}
	c.runs = kept
	return out, err
}

// historyCache keeps the session index between calls: a hub read saves no
// file, and reading every transcript again takes tens of seconds.
type historyCache struct {
	mu  sync.Mutex
	idx history.Index
}

// current is the index brought up to date; it starts from the one `aval history` saved.
func (h *historyCache) current(c cmdIO, home string) history.Index {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.idx.Version == 0 {
		h.idx = history.Load(historyCachePath(home, c))
	}
	h.idx, _ = history.Build(h.idx, historyRoots(c, home), relay.Redact)
	return h.idx
}

// search is history.search: one page of the sessions `aval history` searches.
func (h *historyCache) search(c cmdIO, home string, p api.HistoryParams) api.History {
	// One more than the page tells whether any was left out.
	found := history.Search(h.current(c, home), history.Query{Text: p.Query, Before: p.Before, Limit: p.Limit + 1})
	out := api.History{More: len(found) > p.Limit}
	root := ""
	if p.Cwd != "" {
		root = relayRootOf(p.Cwd)
	}
	for _, r := range found[:min(len(found), p.Limit)] {
		here := root != "" && (r.Cwd == root || strings.HasPrefix(r.Cwd, root+string(filepath.Separator)))
		out.Rows = append(out.Rows, api.HistoryRow{ID: r.ID, Agent: "claude", Cwd: r.Cwd, Project: r.Project, Excerpt: r.Excerpt, Last: r.Last.UTC(), Resume: r.Resume, Here: here})
	}
	return out
}

// hubSandboxes lists the dev-mode sandboxes, as `aval dev ls`.
func hubSandboxes(getenv func(string) string, home string) ([]api.Sandbox, error) {
	infos, err := devmode.List(devmode.BaseDir(getenv, cmp.Or(getenv("AVAL_DEV_REAL_HOME"), home)))
	out := make([]api.Sandbox, 0, len(infos))
	for _, i := range infos {
		out = append(out, api.Sandbox{Name: i.Name, Root: i.Root, Ready: i.Ready})
	}
	return out, err
}

// lastDeny is the guard's last deny, timed by its file; nil when there is
// none or it does not parse.
func lastDeny(getenv func(string) string, home string) *api.GuardDeny {
	path := guard.LastDenyPath(getenv, home)
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	fi, err := os.Stat(path)
	d, ok := guard.ParseDenied(string(b))
	if err != nil || !ok {
		return nil
	}
	return &api.GuardDeny{Time: fi.ModTime().UTC(), Command: d.Command, Rule: d.Rule, Exact: d.Exact, Agent: d.Agent, Cwd: d.Cwd}
}

// hubRelayLog is `aval relay log --json`, only the relays of the repository
// holding cwd when cwd is set.
func hubRelayLog(c cmdIO, cwd string) (json.RawMessage, error) {
	metrics := []statefs.Metric{}
	if store, ok := relayStore(c.env); ok {
		all, err := store.ReadMetrics()
		if err != nil {
			return nil, err
		}
		root := ""
		if cwd != "" {
			root = relayRootOf(cwd)
		}
		for _, m := range all {
			if root == "" || m.Repo == root {
				metrics = append(metrics, m)
			}
		}
	}
	return json.Marshal(metrics)
}
