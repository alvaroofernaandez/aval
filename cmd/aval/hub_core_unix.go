//go:build unix

package main

import (
	"encoding/json"
	"os"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/guard"
	"github.com/alvaroofernaandez/aval/internal/agent/lessons"
	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/backup"
	"github.com/alvaroofernaandez/aval/internal/core/doctor"
	"github.com/alvaroofernaandez/aval/internal/core/secrets"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/facts"
)

// coreHub is the sources of core's hub reads, the same reads the CLI makes:
// `aval guard`, `aval secrets list`, `aval relay status --json` and
// `aval doctor --json`, `aval notes`, `aval lesson list` and
// `aval restore --list`. store is the keychain, taken at each call.
func coreHub(c cmdIO, home string, store func() secrets.Store) api.Hub {
	return api.Hub{
		GuardLevels: func(cwd string) []api.GuardRule {
			o := guard.RunOptions{Home: home, Getenv: c.env, ReadFile: os.ReadFile, Exists: exists}
			var out []api.GuardRule
			for _, l := range guard.Levels(cwd, o) {
				out = append(out, api.GuardRule{Rule: l.Rule, Level: l.Level, Layer: l.Layer})
			}
			return out
		},
		SecretNames: func() ([]string, error) { return store().List() },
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
		Doctor: func() ([]doctor.Result, error) {
			repo, err := resolveRepoWith("", c.env)
			if err != nil {
				return nil, err
			}
			return doctor.Run(doctorOptions(repo, home)), nil
		},
		Notes:   hubNotes,
		Lessons: func() []api.Lesson { return hubLessons(lessonsOptions(c.env).Dir) },
		Backups: func() ([]api.Backup, error) { return hubBackups(home) },
	}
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

// hubBackups lists the backup runs under home, as `aval restore --list`.
func hubBackups(home string) ([]api.Backup, error) {
	runs, err := backup.NewStore(home).List()
	out := make([]api.Backup, 0, len(runs))
	for _, r := range runs {
		out = append(out, api.Backup{ID: r.ID, Time: r.Time, Entries: r.Entries, Pinned: r.Pinned, Failed: r.Failed, Pending: r.Pending, Legacy: r.Legacy, Reason: r.Reason, Origin: r.Origin})
	}
	return out, err
}
