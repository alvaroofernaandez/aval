//go:build unix

package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// gitRepoHere makes the working directory a git repo with one commit.
func gitRepoHere(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "t")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "t@t")
	}
	if err := os.WriteFile(".gitignore", []byte(".env*\n.worktrees/\ncore.sock\nstate/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", ".gitignore"}, {"commit", "-q", "-m", "init"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func TestCtlTaskNewLsRm(t *testing.T) {
	ctl := startCore(t)
	gitRepoHere(t)

	r := ctl("task", "new", "login-fix")
	fields := strings.Split(strings.TrimSpace(r.stdout), "\t")
	if r.code != 0 || len(fields) != 3 || fields[0] != "login-fix" || !strings.HasSuffix(fields[1], "/.worktrees/login-fix") {
		t.Fatalf("task new: exit %d, stdout %q, stderr %q; want name, path and port, tab separated", r.code, r.stdout, r.stderr)
	}
	if r := ctl("task", "ls"); r.code != 0 || !strings.Contains(r.stdout, "login-fix") || !strings.Contains(r.stdout, fields[2]) {
		t.Errorf("task ls: exit %d, stdout %q", r.code, r.stdout)
	}
	if r := ctl("task", "ls", "--json"); !strings.Contains(r.stdout, `"workspace": "task-login-fix"`) {
		t.Errorf("task ls --json: %q", r.stdout)
	}
	if err := os.WriteFile(fields[1]+"/dirty.txt", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := ctl("task", "rm", "login-fix"); r.code != 1 || !strings.Contains(r.stderr, "uncommitted") {
		t.Errorf("task rm of a dirty tree: exit %d, stderr %q; want 1", r.code, r.stderr)
	}
	if err := os.Remove(fields[1] + "/dirty.txt"); err != nil {
		t.Fatal(err)
	}
	if r := ctl("task", "rm", "login-fix"); r.code != 0 {
		t.Errorf("task rm: exit %d, stderr %q", r.code, r.stderr)
	}
	for _, args := range [][]string{{"task"}, {"task", "new"}, {"task", "frob", "x"}, {"task", "rm"}} {
		if r := ctl(args...); r.code != 2 {
			t.Errorf("ctl %v: exit %d, want 2", args, r.code)
		}
	}
}
