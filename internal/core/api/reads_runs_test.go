//go:build unix

package api_test

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	corerun "github.com/alvaroofernaandez/aval/internal/core/run"
)

func runInfo(r corerun.Run) api.RunInfo {
	return api.RunInfo{ID: r.ID, File: r.File, Item: r.Item, Path: r.Path, Branch: r.Branch, Terminal: r.Terminal, State: string(r.State), Started: r.Started}
}

func newRun(id string, state corerun.State, started time.Time) corerun.Run {
	return corerun.Run{ID: id, File: "odd/tasks/x.md", Item: "T1", Path: "/w/" + id, Branch: id, Terminal: "t1", State: state, Started: started.UTC()}
}

func runStore(t *testing.T) corerun.Store {
	return corerun.Store{Dir: filepath.Join(t.TempDir(), "runs")}
}

// nextRun is the next run.changed within d, or false.
func nextRun(w *wire, d time.Duration) (api.Event, bool) {
	deadline := time.Now().Add(d)
	for {
		e, _, err := w.read(time.Until(deadline))
		if err != nil {
			return api.Event{}, false
		}
		if e.Event == api.EvRun {
			return e, true
		}
	}
}

func expectRun(t *testing.T, w *wire, want api.RunInfo, removed bool) {
	t.Helper()
	e, ok := nextRun(w, 3*time.Second)
	if !ok {
		t.Fatalf("no run.changed within 3s for %+v (removed %v)", want, removed)
	}
	if e.Run == nil || !reflect.DeepEqual(*e.Run, want) || e.Removed != removed {
		t.Fatalf("run.changed = %+v removed %v, want %+v removed %v", e.Run, e.Removed, want, removed)
	}
}

func TestRunsLsListsTheStoreOldestFirst(t *testing.T) {
	store := runStore(t)
	t0 := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	older, newer := newRun("a", corerun.Done, t0), newRun("b", corerun.Running, t0.Add(time.Hour))
	for _, r := range []corerun.Run{newer, older} {
		if err := store.Claim(r); err != nil {
			t.Fatal(err)
		}
	}
	c := dial(t, start(t, api.Options{RunsDir: store.Dir}))
	var got []api.RunInfo
	if err := c.Call("runs.ls", nil, &got); err != nil {
		t.Fatal(err)
	}
	want := []api.RunInfo{runInfo(older), runInfo(newer)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("runs.ls = %+v, want %+v", got, want)
	}
}

func TestRunsLsWithoutRunsIsAnEmptyList(t *testing.T) {
	for name, o := range map[string]api.Options{"no store": {}, "no runs yet": {RunsDir: filepath.Join(t.TempDir(), "runs")}} {
		c := dial(t, start(t, o))
		var raw json.RawMessage
		if err := c.Call("runs.ls", nil, &raw); err != nil || string(raw) != "[]" {
			t.Errorf("%s: runs.ls = %s (%v), want []", name, raw, err)
		}
	}
}

func TestRunChangedFollowsAnotherProcessesStoreWrites(t *testing.T) {
	store := runStore(t)
	w := dialWire(t, start(t, api.Options{RunsDir: store.Dir}))
	if err := w.call("subscribe", api.SubscribeParams{}); err != nil {
		t.Fatal(err)
	}
	r := newRun("a", corerun.Preparing, time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC))
	if err := store.Claim(r); err != nil {
		t.Fatal(err)
	}
	expectRun(t, w, runInfo(r), false)

	r.State = corerun.Running
	if err := store.Save(r); err != nil {
		t.Fatal(err)
	}
	expectRun(t, w, runInfo(r), false)

	if err := store.Delete("a"); err != nil {
		t.Fatal(err)
	}
	expectRun(t, w, runInfo(r), true)
	if e, ok := nextRun(w, 1500*time.Millisecond); ok {
		t.Errorf("unexpected run.changed %+v after the last change", e)
	}
}

func TestRunChangedGoesToEverySubscriberAndNotToThoseWhoNeverSubscribed(t *testing.T) {
	store := runStore(t)
	sock := start(t, api.Options{RunsDir: store.Dir})
	subs := []*wire{dialWire(t, sock), dialWire(t, sock)}
	idle := dialWire(t, sock)
	for _, w := range subs {
		if err := w.call("subscribe", api.SubscribeParams{}); err != nil {
			t.Fatal(err)
		}
	}
	r := newRun("a", corerun.Running, time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC))
	if err := store.Claim(r); err != nil {
		t.Fatal(err)
	}
	for _, w := range subs {
		expectRun(t, w, runInfo(r), false)
	}
	if e, ok := nextRun(idle, 100*time.Millisecond); ok {
		t.Errorf("a connection that did not subscribe got %+v", e)
	}
}

func TestRunsPollerRunsOnlyWhileASubscriberExists(t *testing.T) {
	store := runStore(t)
	var mu sync.Mutex
	var log []bool
	hook := func(started bool) {
		mu.Lock()
		defer mu.Unlock()
		log = append(log, started)
	}
	closed := make(chan struct{}, 4)
	sock := start(t, api.WithConnClosed(api.WithRunPoller(api.Options{RunsDir: store.Dir}, hook), func() { closed <- struct{}{} }))
	snapshot := func() []bool {
		mu.Lock()
		defer mu.Unlock()
		return append([]bool(nil), log...)
	}

	idle := dialWire(t, sock) // a connection with no subscription starts nothing
	if got := snapshot(); len(got) != 0 {
		t.Fatalf("poller log with no subscriber = %v, want empty", got)
	}
	var ws []*wire
	for range 2 {
		w := dialWire(t, sock)
		if err := w.call("subscribe", api.SubscribeParams{}); err != nil {
			t.Fatal(err)
		}
		ws = append(ws, w)
	}
	if got := snapshot(); !reflect.DeepEqual(got, []bool{true}) {
		t.Fatalf("poller log with two subscribers = %v, want one start", got)
	}
	ws[0].c.Close()
	<-closed
	if got := snapshot(); !reflect.DeepEqual(got, []bool{true}) {
		t.Errorf("poller log after one hang-up = %v, want still one start", got)
	}
	ws[1].c.Close()
	<-closed
	if got := snapshot(); !reflect.DeepEqual(got, []bool{true, false}) {
		t.Errorf("poller log after the last hang-up = %v, want a stop", got)
	}
	idle.c.Close()
}

// commitIn makes one commit in the worktree dir and returns its hash.
func commitIn(t *testing.T, dir string) string {
	t.Helper()
	for _, args := range [][]string{{"commit", "-q", "--allow-empty", "-m", "work"}, {"rev-parse", "HEAD"}} {
		c := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		c.Dir = dir
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		if args[0] == "rev-parse" {
			return strings.TrimSpace(string(out))
		}
	}
	return ""
}

func TestRunsCarryTheTitleAndTheCommitOfTheirBranch(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if out, err := exec.Command("git", "-C", r, "worktree", "add", "-q", "-b", "x-t1", wt).CombinedOutput(); err != nil {
		t.Fatalf("worktree add: %v\n%s", err, out)
	}
	store := runStore(t)
	run := newRun("x-t1", corerun.Running, time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC))
	run.Path, run.Branch, run.Title = wt, "x-t1", "do the first thing"
	if err := store.Claim(run); err != nil {
		t.Fatal(err)
	}
	sock := start(t, api.Options{RunsDir: store.Dir})
	c := dial(t, sock)
	ls := func() api.RunInfo {
		t.Helper()
		var got []api.RunInfo
		if err := c.Call("runs.ls", nil, &got); err != nil || len(got) != 1 {
			t.Fatalf("runs.ls = %+v (%v)", got, err)
		}
		return got[0]
	}
	want := runInfo(run)
	want.Title = "do the first thing"
	if got := ls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("without commits: %+v, want %+v", got, want)
	}

	w := dialWire(t, sock)
	if err := w.call("subscribe", api.SubscribeParams{}); err != nil {
		t.Fatal(err)
	}
	if e, ok := nextRun(w, 1500*time.Millisecond); ok {
		t.Fatalf("run.changed %+v before any commit", e)
	}
	want.Commit = commitIn(t, wt)
	if got := ls(); !reflect.DeepEqual(got, want) {
		t.Errorf("with one commit: %+v, want %+v", got, want)
	}
	expectRun(t, w, want, false)
}

func TestAnEndedRunKeepsItsCommitWithoutLookingAtGitAgain(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if out, err := exec.Command("git", "-C", r, "worktree", "add", "-q", "-b", "x-t1", wt).CombinedOutput(); err != nil {
		t.Fatalf("worktree add: %v\n%s", err, out)
	}
	commit := commitIn(t, wt)
	store := runStore(t)
	run := newRun("x-t1", corerun.Done, time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC))
	run.Path, run.Branch = wt, "x-t1"
	if err := store.Claim(run); err != nil {
		t.Fatal(err)
	}
	sock := start(t, api.Options{RunsDir: store.Dir})
	w := dialWire(t, sock)
	if err := w.call("subscribe", api.SubscribeParams{}); err != nil {
		t.Fatal(err)
	}
	if e, ok := nextRun(w, 1500*time.Millisecond); ok {
		t.Fatalf("run.changed %+v before the worktree went", e)
	}
	// Were git asked again, the commit would vanish with the worktree.
	if out, err := exec.Command("git", "-C", r, "worktree", "remove", "--force", wt).CombinedOutput(); err != nil {
		t.Fatalf("worktree remove: %v\n%s", err, out)
	}
	if e, ok := nextRun(w, 1500*time.Millisecond); ok {
		t.Fatalf("run.changed %+v for an ended run (commit was %s)", e, commit)
	}
}

func TestRunsCarryTheirTestCountsOnlyOnceRecorded(t *testing.T) {
	store := runStore(t)
	t0 := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	tested, untested := newRun("a", corerun.Running, t0), newRun("b", corerun.Running, t0.Add(time.Hour))
	tested.Tests = corerun.Tests{Passed: 6, Total: 9}
	for _, r := range []corerun.Run{tested, untested} {
		if err := store.Claim(r); err != nil {
			t.Fatal(err)
		}
	}
	sock := start(t, api.Options{RunsDir: store.Dir})
	var got []map[string]json.RawMessage
	if err := dial(t, sock).Call("runs.ls", nil, &got); err != nil || len(got) != 2 {
		t.Fatalf("runs.ls = %v (%v)", got, err)
	}
	if string(got[0]["tests"]) != `{"passed":6,"total":9}` {
		t.Errorf("tests of a run with a test run = %s, want 6 of 9", got[0]["tests"])
	}
	if raw, ok := got[1]["tests"]; ok {
		t.Errorf("tests of a run with none = %s, want no field", raw)
	}

	w := dialWire(t, sock)
	if err := w.call("subscribe", api.SubscribeParams{}); err != nil {
		t.Fatal(err)
	}
	untested.Tests = corerun.Tests{Passed: 1, Total: 1}
	if err := store.Save(untested); err != nil {
		t.Fatal(err)
	}
	e, ok := nextRun(w, 3*time.Second)
	if !ok || e.Run == nil || e.Run.ID != "b" || e.Run.Tests != (api.RunTests{Passed: 1, Total: 1}) {
		t.Fatalf("run.changed = %+v (%v), want b with 1 of 1", e.Run, ok)
	}
}
