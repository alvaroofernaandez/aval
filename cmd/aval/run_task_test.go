//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const taskPlan = "# p\n\n- [ ] T1 first\n- [ ] T2 second\n- [ ] T3 third\n"

// taskRepo serves a core in a fresh git repo that holds odd/tasks/p.md, and
// returns a runner of `aval run` aimed at it, the plan path and the env.
func taskRepo(t *testing.T) (func(args ...string) invocation, string, map[string]string) {
	t.Helper()
	startCore(t)
	gitRepoHere(t)
	if err := os.MkdirAll("odd/tasks", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("odd/tasks/p.md", []byte(taskPlan), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "odd"}, {"commit", "-q", "-m", "plan"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	env := map[string]string{"HOME": t.TempDir(), "AVAL_LANG": "en"}
	return func(args ...string) invocation {
		return runIn(t, env, "", append([]string{"run", "--socket", "core.sock"}, args...)...)
	}, "odd/tasks/p.md", env
}

// agentScript is an agent that exits with code, whatever it is asked.
func agentScript(t *testing.T, code string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "agent.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\nexit "+code+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunTaskDoneBlockedListStopClean(t *testing.T) {
	started := fakeNotifier(t, nil)
	aval, plan, _ := taskRepo(t)

	r := aval("--agent", agentScript(t, "0"), "--task", plan+"#T1")
	if r.code != 0 || !strings.Contains(r.stdout, "p-t1") || !strings.Contains(r.stdout, "done") {
		t.Fatalf("T1: exit %d, stdout %q, stderr %q; want done", r.code, r.stdout, r.stderr)
	}
	if len(*started) != 1 {
		t.Fatalf("done: %d notifications, want 1", len(*started))
	}
	r = aval("--agent", agentScript(t, "3"), "--task", plan+"#T2")
	if r.code != 1 || !strings.Contains(r.stdout, "blocked") || len(*started) != 2 {
		t.Fatalf("T2: exit %d, stdout %q, notifications %d; want blocked, exit 1, 2 notifications", r.code, r.stdout, len(*started))
	}
	if r := aval("--list"); r.code != 0 || !strings.Contains(r.stdout, "p-t1") || !strings.Contains(r.stdout, "done") || !strings.Contains(r.stdout, "blocked") {
		t.Fatalf("list: exit %d, stdout %q", r.code, r.stdout)
	}
	if r := aval("--stop", "p-t2"); r.code != 0 {
		t.Fatalf("stop: exit %d, stderr %q", r.code, r.stderr)
	}
	if r := aval("--list"); !strings.Contains(r.stdout, "stopped") {
		t.Fatalf("list after stop: %q", r.stdout)
	}
	r = aval("--clean")
	if r.code != 0 || !strings.Contains(r.stdout, "p-t1") || !strings.Contains(r.stdout, "p-t2") {
		t.Fatalf("clean: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(".worktrees/p-t1"); !os.IsNotExist(err) {
		t.Fatalf("worktree of a finished clean run still there: %v", err)
	}
	if got, _ := os.ReadFile(plan); string(got) != taskPlan {
		t.Fatalf("the plan changed:\n%s", got)
	}
}

func TestRunTaskRefusesWhatIsRunningOrUnknown(t *testing.T) {
	fakeNotifier(t, nil)
	aval, plan, env := taskRepo(t)
	agent := agentScript(t, "0")
	if r := aval("--agent", agent, "--task", plan+"#T9"); r.code != 1 {
		t.Fatalf("unknown item: exit %d, stderr %q; want 1", r.code, r.stderr)
	}
	runs := filepath.Join(env["HOME"], ".local", "state", "aval", "runs")
	if err := os.MkdirAll(runs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runs, "p-t3.json"), []byte(`{"id":"p-t3","state":"running"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := aval("--agent", agent, "--task", plan+"#T3"); r.code != 1 || !strings.Contains(r.stderr, "already running") {
		t.Fatalf("running item: exit %d, stderr %q; want 1 and already running", r.code, r.stderr)
	}
}

func TestRunTaskUsageAndNoCore(t *testing.T) {
	fakeNotifier(t, nil)
	aval, plan, env := taskRepo(t)
	if r := aval(); r.code != 2 || !strings.Contains(r.stderr, "usage: aval run") {
		t.Fatalf("no flags: exit %d, stderr %q; want 2", r.code, r.stderr)
	}
	r := runIn(t, env, "", "run", "--socket", "none.sock", "--task", plan+"#T1")
	if r.code != 3 || !strings.Contains(r.stderr, "aval ctl serve") {
		t.Fatalf("no core: exit %d, stderr %q; want 3", r.code, r.stderr)
	}
	if r := aval("--list"); strings.Contains(r.stdout, "p-t1") { // the failed start left no claim
		t.Fatalf("a failed start left a run: %q", r.stdout)
	}
}
