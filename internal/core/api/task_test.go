//go:build unix

package api_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

// repo is a git repo with one commit, and the absolute path of it.
func repo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	r, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r, ".gitignore"), []byte(".env*\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"commit", "-q", "-m", "init"}} {
		c := exec.Command("git", args...)
		c.Dir = r
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return r
}

func newTask(t *testing.T, c *client.Conn, cwd, name string) api.TaskInfo {
	t.Helper()
	var ti api.TaskInfo
	if err := c.Call("task.new", api.TaskNewParams{Cwd: cwd, Name: name}, &ti); err != nil {
		t.Fatalf("task.new %s: %v", name, err)
	}
	return ti
}

func TestTaskNewListRemove(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	r := repo(t)

	a := newTask(t, c, r, "login")
	if a.Path != filepath.Join(r, ".worktrees", "login") || a.Branch != "login" || a.Workspace != "task-login" || a.Port < 3100 {
		t.Fatalf("task.new = %+v", a)
	}
	b := newTask(t, c, r, "api")
	if a.Port == b.Port {
		t.Errorf("two tasks share port %d", a.Port)
	}
	if again := newTask(t, c, r, "login"); again != a {
		t.Errorf("task.new again = %+v, want the same %+v", again, a)
	}

	var got []api.TaskInfo
	if err := c.Call("task.ls", api.TaskLsParams{Cwd: r}, &got); err != nil || len(got) != 2 {
		t.Fatalf("task.ls = %+v, %v; want 2 tasks", got, err)
	}

	if err := os.WriteFile(filepath.Join(a.Path, "x.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.Call("task.rm", api.TaskRmParams{Cwd: r, Name: "login"}, nil); !errors.Is(err, api.ErrDirty) {
		t.Errorf("task.rm of a dirty tree: %v, want ErrDirty", err)
	}
	var rm api.TaskRmResult
	if err := c.Call("task.rm", api.TaskRmParams{Cwd: r, Name: "api"}, &rm); err != nil || rm.BranchKept {
		t.Errorf("task.rm of a clean merged task = %+v, %v", rm, err)
	}
	if err := c.Call("task.rm", api.TaskRmParams{Cwd: r, Name: "api"}, nil); !errors.Is(err, api.ErrNotFound) {
		t.Errorf("task.rm of a removed task: %v, want ErrNotFound", err)
	}
}

func TestTaskRefusesBadInput(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	r := repo(t)
	for _, p := range []api.TaskNewParams{{Cwd: r, Name: "a/b"}, {Cwd: r, Name: "ok", Base: "nope"}, {Cwd: t.TempDir(), Name: "ok"}} {
		if err := c.Call("task.new", p, nil); !errors.Is(err, api.ErrBadRequest) {
			t.Errorf("task.new %+v: %v, want ErrBadRequest", p, err)
		}
	}
}

func TestAgentsRunInTheTaskWorkspace(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	a := newTask(t, c, repo(t), "login")
	var r api.RunResult
	if err := c.Call("run", api.RunParams{Command: []string{"sh"}, Cwd: a.Path, Workspace: a.Workspace}, &r); err != nil {
		t.Fatal(err)
	}
	if got := ls(t, c); len(got) != 1 || got[0].Workspace != a.Workspace || got[0].Cwd != a.Path {
		t.Errorf("ls = %+v, want one terminal in %s at %s", got, a.Workspace, a.Path)
	}
}

func TestTaskRmRefusesWhileATerminalRunsInTheWorktree(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	r := repo(t)
	a, b := newTask(t, c, r, "login"), newTask(t, c, r, "login-api")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(a.Path, link); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, cwd := range []string{a.Path, filepath.Join(a.Path, "src"), link, b.Path, r} {
		var got api.RunResult
		if err := c.Call("run", api.RunParams{Command: []string{"sh"}, Cwd: cwd}, &got); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, got.ID)
	}

	rm := api.TaskRmParams{Cwd: r, Name: "login"}
	var ae *api.Error
	if err := c.Call("task.rm", rm, nil); !errors.Is(err, api.ErrHasChildren) || !errors.As(err, &ae) {
		t.Fatalf("task.rm with running terminals: %v, want ErrHasChildren", err)
	}
	var data api.TaskRmRefused
	if err := json.Unmarshal(ae.Data, &data); err != nil || !slices.Equal(data.Terminals, ids[:3]) {
		t.Errorf("data = %s (%v), want the terminals %v", ae.Data, err, ids[:3])
	}
	if _, err := os.Stat(a.Path); err != nil {
		t.Errorf("the refused worktree: %v, want it kept", err)
	}

	for _, id := range ids[:3] {
		if err := c.Call("kill", api.KillParams{ID: id}, nil); err != nil {
			t.Fatal(err)
		}
		if err := c.Call("wait", api.WaitParams{ID: id}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Call("task.rm", rm, nil); err != nil {
		t.Errorf("task.rm once they exited: %v", err)
	}
}
