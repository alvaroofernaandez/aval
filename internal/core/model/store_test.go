package model

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStateDirFollowsXDG(t *testing.T) {
	home, state := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, c := range []struct{ xdg, want string }{
		{state, filepath.Join(state, "aval", "core")},
		{"", filepath.Join(home, ".local", "state", "aval", "core")},
		{"relative/state", filepath.Join(home, ".local", "state", "aval", "core")},
	} {
		t.Setenv("XDG_STATE_HOME", c.xdg)
		if got, err := StateDir(); err != nil || got != c.want {
			t.Errorf("XDG_STATE_HOME=%q: %q, %v; want %q", c.xdg, got, err, c.want)
		}
	}
}

// persist loads dir and applies and appends each event, like the daemon.
func persist(t *testing.T, dir string, events []Event) (*Store, Model) {
	t.Helper()
	s, m, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if m, err = m.Apply(e); err != nil {
			t.Fatalf("apply %s: %v", e.Op, err)
		}
		if err := s.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	return s, m
}

func load(t *testing.T, dir string) Model {
	t.Helper()
	_, m, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRestartBringsBackTheSameTree(t *testing.T) {
	dir := t.TempDir()
	events := story()
	s, m := persist(t, dir, events[:3])
	if err := s.Snapshot(m); err != nil {
		t.Fatal(err)
	}
	_, m = persist(t, dir, events[3:])
	want := replay(t, events)
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("model in the store after the snapshot:\n%s\nwant\n%s", dumpModel(m), dumpModel(want))
	}
	if got := load(t, dir); !reflect.DeepEqual(got, want) {
		t.Fatalf("after a restart:\n%s\nwant\n%s", dumpModel(got), dumpModel(want))
	}
}

func TestJournalIsReplayedAfterACut(t *testing.T) {
	dir := t.TempDir()
	events := story()
	persist(t, dir, events)
	journal := filepath.Join(dir, "journal.jsonl")
	info, err := os.Stat(journal)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(journal, info.Size()-5); err != nil {
		t.Fatal(err)
	}
	want := replay(t, events[:len(events)-1])
	if got := load(t, dir); !reflect.DeepEqual(got, want) {
		t.Fatalf("after the cut:\n%s\nwant every event but the last:\n%s", dumpModel(got), dumpModel(want))
	}
	_, m := persist(t, dir, events[len(events)-1:])
	if got := load(t, dir); !reflect.DeepEqual(got, m) {
		t.Fatalf("an event appended after the cut was lost:\n%s", dumpModel(got))
	}
}

func TestSnapshotSurvivesACrashAroundIt(t *testing.T) {
	dir := t.TempDir()
	s, m := persist(t, dir, story())
	journal, err := os.ReadFile(filepath.Join(dir, "journal.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Snapshot(m); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "snapshot.json.tmp")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the temp file is left behind: %v", err)
	}
	// A crash after the rename and before the journal is emptied, and a half
	// written temp file from a later crash.
	write(t, filepath.Join(dir, "journal.jsonl"), string(journal))
	write(t, filepath.Join(dir, "snapshot.json.tmp"), `{"version":1,"seq":`)
	if got := load(t, dir); !reflect.DeepEqual(got, m) {
		t.Fatalf("after the crash:\n%s\nwant\n%s", dumpModel(got), dumpModel(m))
	}
}

func TestLoadRejectsStateItCannotReadAndKeepsIt(t *testing.T) {
	const empty = `{"version":1,"seq":0,"model":{}}`
	for _, c := range []struct {
		name, snapshot, journal string
		want                    error
	}{
		{"unknown version", `{"version":99,"seq":0,"model":{"spaces":"new"}}`, "", ErrUnknownVersion},
		{"corrupt journal line", empty, "{\"seq\":1,\"op\":\"workspace\"\nnot json\n", ErrCorruptJournal},
		{"journal event that does not apply", empty, "{\"seq\":1,\"op\":\"close\",\"pane\":\"p1\"}\n", ErrCorruptJournal},
		{"gap in the journal", empty, "{\"seq\":2,\"op\":\"workspace\",\"workspace\":\"w1\"}\n", ErrCorruptJournal},
	} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, "snapshot.json"), c.snapshot)
		write(t, filepath.Join(dir, "journal.jsonl"), c.journal)
		if _, _, err := Load(dir); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.name, err, c.want)
		}
		for name, body := range map[string]string{"snapshot.json": c.snapshot, "journal.jsonl": c.journal} {
			if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != body {
				t.Errorf("%s: %s changed to %q", c.name, name, got)
			}
		}
	}
}

func TestRestoreRelaunchesWhatCanRestartAndKeepsTheRestExited(t *testing.T) {
	x3 := term("x3")
	x3.NoRestart = true
	m := replay(t, append(story(),
		Event{Op: OpSplit, Target: "p1", Pane: "p3", Dir: Column, Terminal: x3},
		Event{Op: OpState, Pane: "p3", State: Alive},
		Event{Op: OpState, Pane: "p3", State: Alive, Tail: []byte("last words")},
	))
	before := dumpModel(m)
	got := m.Restore().Workspaces[0].Tabs[0].Panes
	if dumpModel(m) != before {
		t.Fatal("Restore changed its input")
	}
	for p, want := range map[ID]State{"p1": Restoring, "p2": Exited, "p3": Exited} {
		if got[p].State != want {
			t.Errorf("pane %s state %s, want %s", p, got[p].State, want)
		}
	}
	if string(got["p3"].Tail) != "last words" || string(got["p2"].Tail) != "bye" {
		t.Errorf("tails %q and %q, want the last output kept", got["p3"].Tail, got["p2"].Tail)
	}
}
