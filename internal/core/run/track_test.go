package run

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestStartAgainAfterDone(t *testing.T) {
	r, ag, _, path := setup(t)
	ag.events = []Event{{State: "done"}}
	run, _ := r.Start(path, "T1")
	if err := r.Track(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Start(path, "T1"); err != nil {
		t.Fatalf("restart of a done run: %v", err)
	}
}

func TestTransitions(t *testing.T) {
	exit := func(c int) Event { return Event{Exited: true, Code: c} }
	tests := []struct {
		name   string
		events []Event
		state  State
		notes  int
	}{
		{"working", []Event{{State: "working"}}, Running, 0},
		{"idle waits", []Event{{State: "idle"}}, Waiting, 0},
		{"permission waits", []Event{{State: "blocked"}}, Waiting, 0},
		{"waiting then working", []Event{{State: "idle"}, {State: "working"}}, Running, 0},
		{"error blocks", []Event{{State: "error"}}, Blocked, 1},
		{"done", []Event{{State: "working"}, {State: "done"}}, Done, 1},
		{"done then idle then exit is still one", []Event{{State: "done"}, {State: "idle"}, exit(0), exit(1)}, Done, 1},
		{"exit 0 is done", []Event{exit(0)}, Done, 1},
		{"exit 2 blocks", []Event{exit(2)}, Blocked, 1},
		{"error then exit failing: one", []Event{{State: "error"}, exit(2)}, Blocked, 1},
		{"blocked, retry, blocked again: two", []Event{{State: "error"}, {State: "working"}, {State: "error"}}, Blocked, 2},
		{"unknown state is ignored", []Event{{State: "weird"}}, Running, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, ag, sp, path := setup(t)
			run, err := r.Start(path, "T1")
			if err != nil {
				t.Fatal(err)
			}
			ag.events = tc.events
			if err := r.Track(context.Background(), run.ID); err != nil {
				t.Fatal(err)
			}
			got, _ := r.Store.Load(run.ID)
			if got.State != tc.state || len(sp.texts) != tc.notes {
				t.Fatalf("state %s with %d notifications (%q), want %s with %d", got.State, len(sp.texts), sp.texts, tc.state, tc.notes)
			}
		})
	}
}

func TestStopMarksTheRunAndKillsTheAgent(t *testing.T) {
	r, ag, sp, path := setup(t)
	run, _ := r.Start(path, "T1")
	if err := r.Stop(run.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Store.Load(run.ID); got.State != Stopped || ag.stopped != "t1" {
		t.Fatalf("state %s, stopped %q", got.State, ag.stopped)
	}
	ag.events = []Event{{Exited: true, Code: 137}} // the kill's exit reaches a watcher
	if err := r.Track(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Store.Load(run.ID); got.State != Stopped || len(sp.texts) != 0 {
		t.Fatalf("after the exit: state %s, notifications %q", got.State, sp.texts)
	}
	if err := r.Stop("nope"); !errors.Is(err, ErrNoRun) {
		t.Fatalf("unknown run: err = %v, want ErrNoRun", err)
	}
}

func TestCleanAndNoSideEffectsOnARealRepo(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(repo, "odd", "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(".env*\n.worktrees/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(repo, "odd", "tasks", "p.md")
	if err := os.WriteFile(path, []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "init")
	before := gitIn(t, repo, "rev-list", "--all", "--count")

	ag, sp := &fakeAgents{}, &spy{}
	r := &Runner{Store: Store{t.TempDir()}, Worktrees: Git{Dir: repo}, Agents: ag, Notifier: sp, Agent: []string{"claude"}}
	a, err := r.Start(path, "T1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Start(path, "T2")
	if err != nil {
		t.Fatal(err)
	}
	ag.events = []Event{{State: "done"}}
	for _, id := range []string{a.ID, b.ID} {
		if err := r.Track(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(b.Path, "work.txt"), []byte("x"), 0o644); err != nil { // T2 left changes
		t.Fatal(err)
	}

	removed, kept, err := r.Clean()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(removed, []string{a.ID}) || !slices.Equal(kept, []string{b.ID}) {
		t.Fatalf("removed %v kept %v", removed, kept)
	}
	if _, err := os.Stat(a.Path); !os.IsNotExist(err) {
		t.Fatalf("clean worktree still there: %v", err)
	}
	if _, err := os.Stat(b.Path); err != nil {
		t.Fatalf("dirty worktree gone: %v", err)
	}
	if _, err := r.Store.Load(a.ID); !errors.Is(err, ErrNoRun) {
		t.Fatalf("record of a removed run: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != plan {
		t.Fatalf("the plan file changed:\n%s", got)
	}
	if after := gitIn(t, repo, "rev-list", "--all", "--count"); after != before {
		t.Fatalf("commits %s -> %s", before, after)
	}
}

func TestTrackRecordsTheAgentsLastTestRun(t *testing.T) {
	r, ag, _, path := setup(t)
	r.Transcripts = t.TempDir()
	run, err := r.Start(path, "T1")
	if err != nil {
		t.Fatal(err)
	}
	dir := TranscriptDir(r.Transcripts, run.Path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTranscript(t, dir, "s.jsonl", time.Now(), call(t, "1", "go test ./...", goOut))
	ag.events = []Event{{State: "working"}, {State: "idle"}}
	if err := r.Track(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Store.Load(run.ID); got.Tests != (Tests{Passed: 2, Total: 3}) {
		t.Fatalf("tests = %+v, want 2 of 3", got.Tests)
	}
}
