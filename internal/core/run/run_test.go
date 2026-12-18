package run

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/worktree"
)

type fakeWT struct{ dir string }

func (f fakeWT) New(name string) (worktree.Task, error) {
	return worktree.Task{Name: name, Path: filepath.Join(f.dir, name), Branch: name}, nil
}
func (f fakeWT) Remove(string) (bool, error) { return false, nil }

type fakeAgents struct {
	cmd, cwd, workspace string
	events              []Event
	stopped             string
}

func (f *fakeAgents) Start(cmd []string, cwd, ws string) (string, error) {
	f.cmd, f.cwd, f.workspace = strings.Join(cmd, "\x00"), cwd, ws
	return "t1", nil
}
func (f *fakeAgents) Stop(id string) error { f.stopped = id; return nil }
func (f *fakeAgents) Watch(_ context.Context, _ string, on func(Event)) error {
	for _, e := range f.events {
		on(e)
	}
	return nil
}

type spy struct{ texts []string }

func (s *spy) Notify(text string) error { s.texts = append(s.texts, text); return nil }

const plan = "# p\n\n- [ ] T1 do the first thing\n      across two lines\n- [ ] T2 second\n"

func setup(t *testing.T) (*Runner, *fakeAgents, *spy, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "p.md")
	if err := os.WriteFile(path, []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	ag, sp := &fakeAgents{}, &spy{}
	return &Runner{
		Store: Store{filepath.Join(dir, "runs")}, Worktrees: fakeWT{filepath.Join(dir, "wt")},
		Agents: ag, Notifier: sp, Agent: []string{"claude"}, Now: func() time.Time { return time.Unix(100, 0) },
	}, ag, sp, path
}

func TestStartRecordsTheRun(t *testing.T) {
	r, ag, _, path := setup(t)
	got, err := r.Start(path, "T1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "p-t1" || got.State != Running || got.Terminal != "t1" || got.Branch != "p-t1" {
		t.Fatalf("run = %+v", got)
	}
	args := strings.Split(ag.cmd, "\x00")
	if args[0] != "claude" || len(args) != 2 || !strings.Contains(args[1], "do the first thing across two lines") || !strings.Contains(args[1], "AGENTS.md") {
		t.Fatalf("agent command = %q", args)
	}
	if ag.cwd != got.Path || ag.workspace != "task-p-t1" {
		t.Fatalf("cwd %q workspace %q", ag.cwd, ag.workspace)
	}
	again, err := Store{r.Store.Dir}.Load("p-t1") // a new process reads the same file
	if err != nil || again != got || got.Started.Location() != time.UTC {
		t.Fatalf("reloaded = %+v, %v; want %+v", again, err, got)
	}
}

func TestStartRefusesAnItemAlreadyRunning(t *testing.T) {
	r, _, _, path := setup(t)
	if _, err := r.Start(path, "T1"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Start(path, "T1"); !errors.Is(err, ErrRunning) {
		t.Fatalf("second start: err = %v, want ErrRunning", err)
	}
	if _, err := r.Start(path, "T2"); err != nil {
		t.Fatalf("another item: %v", err)
	}
	if _, err := r.Start(path, "T9"); !errors.Is(err, ErrNoItem) {
		t.Fatalf("T9: err = %v, want ErrNoItem", err)
	}
}

func gitIn(t testing.TB, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	c.Dir = dir
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestStartRecordsTheTitleOfTheItem(t *testing.T) {
	r, _, _, path := setup(t)
	got, err := r.Start(path, "T1")
	if want := Items(plan)[0].Text; err != nil || got.Title != want {
		t.Fatalf("title = %q (%v), want %q", got.Title, err, want)
	}
}

func TestCommitIsTheNewestCommitOnlyTheRunBranchHas(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	gitIn(t, repo, "commit", "-q", "--allow-empty", "-m", "init")
	wt := filepath.Join(t.TempDir(), "wt")
	gitIn(t, repo, "worktree", "add", "-q", "-b", "p-t1", wt)

	if got, err := Commit(wt, "p-t1"); err != nil || got != "" {
		t.Fatalf("without commits: %q (%v), want none", got, err)
	}
	gitIn(t, wt, "commit", "-q", "--allow-empty", "-m", "work")
	want := gitIn(t, wt, "rev-parse", "HEAD")
	if got, err := Commit(wt, "p-t1"); err != nil || got != want {
		t.Fatalf("with one commit: %q (%v), want %q", got, err, want)
	}
}
