package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var standupNow = time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

// commitAt commits everything with both git dates set to when.
func commitAt(t *testing.T, dir, msg string, when time.Time) {
	t.Helper()
	gitIn(t, dir, "add", "-A")
	cmd := exec.Command("git", "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", msg)
	cmd.Dir = dir
	d := when.Format(time.RFC3339)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+d, "GIT_COMMITTER_DATE="+d)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("commit: %v\n%s", err, out)
	}
}

func standupRepoFixture(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	commitAt(t, dir, "chore: too old", standupNow.Add(-30*time.Hour))
	commitAt(t, dir, "feat: first", standupNow.Add(-5*time.Hour))
	commitAt(t, dir, "fix: second", standupNow.Add(-3*time.Hour))
	commitAt(t, dir, "docs: third", standupNow.Add(-1*time.Hour))
	writeFile(t, filepath.Join(dir, "odd", "tasks", "plan.md"), "- [x] **T1 done**: shipped\n- [ ] **T2 open**: still to do\n  more text\n- [ ] T3 another\n")
	writeFile(t, filepath.Join(dir, ".aval", "notes.md"), "- [2026-12-07] next: ship the thing\n")
	return dir
}

func runStandupIn(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &out, env: func(string) string { return "" }}
	err := runStandup(args, standupNow, c)
	return out.String(), err
}

func TestStandupJSONCollectsCommitsTasksAndNotes(t *testing.T) {
	dir := standupRepoFixture(t)
	out, err := runStandupIn(t, "--json", dir)
	if err != nil {
		t.Fatal(err)
	}
	var rep standupReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if len(rep.Repos) != 1 || rep.Repos[0].Name != "proj" {
		t.Fatalf("repos = %+v", rep.Repos)
	}
	r := rep.Repos[0]
	var subjects []string
	for _, c := range r.Commits {
		subjects = append(subjects, c.Subject)
	}
	if got, want := strings.Join(subjects, "|"), "docs: third|fix: second|feat: first"; got != want {
		t.Fatalf("commits = %q, want %q", got, want)
	}
	if len(r.Tasks) != 2 || r.Tasks[0].ID != "T2" || r.Tasks[0].File != "plan.md" || r.Tasks[0].Text != "open: still to do more text" || r.Tasks[1].ID != "T3" {
		t.Fatalf("tasks = %+v", r.Tasks)
	}
	if len(r.Notes) != 1 || r.Notes[0].Kind != "next" || r.Notes[0].Text != "ship the thing" {
		t.Fatalf("notes = %+v", r.Notes)
	}
}

func TestStandupJSONIsStable(t *testing.T) {
	dir := standupRepoFixture(t)
	a, err := runStandupIn(t, "--json", dir)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := runStandupIn(t, dir, "--json")
	if a != b {
		t.Fatalf("two runs differ:\n%s\n%s", a, b)
	}
}

func TestStandupEmptyListsAreArrays(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bare")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	commitAt(t, dir, "feat: old", standupNow.Add(-72*time.Hour))
	out, err := runStandupIn(t, "--json", dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"commits":[]`, `"tasks":[]`, `"notes":[]`} {
		if !strings.Contains(strings.ReplaceAll(out, " ", ""), want) {
			t.Fatalf("missing %s in %s", want, out)
		}
	}
}

func TestStandupSinceWidensTheWindow(t *testing.T) {
	dir := standupRepoFixture(t)
	out, err := runStandupIn(t, "--json", "--since", "48h", dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "chore: too old") {
		t.Fatalf("48h window lost the 30h commit: %s", out)
	}
}

func TestStandupRejectsAFolderOutsideGit(t *testing.T) {
	if _, err := runStandupIn(t, "--json", t.TempDir()); !errors.Is(err, errStandupNotRepo) {
		t.Fatalf("err = %v, want errStandupNotRepo", err)
	}
}

func TestStandupNeedsJSONFlag(t *testing.T) {
	var ue *usageError
	if _, err := runStandupIn(t, standupRepoFixture(t)); !errors.As(err, &ue) {
		t.Fatalf("err = %v, want a usage error", err)
	}
}

// TestStandupBudget pins the issue's budget: 20 local repos in under 1 s.
func TestStandupBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("budget test")
	}
	base := t.TempDir()
	args := []string{"--json"}
	for i := range 20 {
		dir := filepath.Join(base, "r"+strings.Repeat("x", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		gitIn(t, dir, "init", "-q", "-b", "main")
		commitAt(t, dir, "feat: one", standupNow.Add(-time.Hour))
		args = append(args, dir)
	}
	start := time.Now()
	if _, err := runStandupIn(t, args...); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("20 repos took %v, budget 1s", d)
	}
}
