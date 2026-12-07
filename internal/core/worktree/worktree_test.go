package worktree_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/worktree"
)

func git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t testing.TB, path, s string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// repo is a git repo with one commit that ignores .env* and .worktrees.
func repo(t testing.TB) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	r, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git(t, r, "init", "-q", "-b", "main")
	write(t, filepath.Join(r, ".gitignore"), ".env*\n.worktrees/\n")
	write(t, filepath.Join(r, "a.txt"), "a\n")
	git(t, r, "add", ".")
	git(t, r, "commit", "-qm", "init")
	return r
}

func TestNewCreatesTheWorktreeBranchAndPort(t *testing.T) {
	r := repo(t)
	write(t, filepath.Join(r, ".env"), "SECRET=1\n")
	write(t, filepath.Join(r, ".env.example"), "SECRET=\n")

	task, err := worktree.New(r, "feat-a", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(r, ".worktrees", "feat-a"); task.Path != want {
		t.Fatalf("path = %q, want %q", task.Path, want)
	}
	if task.Branch != "feat-a" || git(t, task.Path, "branch", "--show-current") != "feat-a" {
		t.Fatalf("branch = %q", task.Branch)
	}
	if task.Port < 3100 || task.Port > 3599 {
		t.Fatalf("port = %d, want 3100-3599", task.Port)
	}
	if b, _ := os.ReadFile(filepath.Join(task.Path, ".env")); string(b) != "SECRET=1\n" {
		t.Fatalf("the ignored .env was not copied: %q", b)
	}
	if _, err := os.Stat(filepath.Join(task.Path, ".env.example")); err == nil {
		t.Fatal(".env.example must not be copied")
	}
}

func TestNewIsStableAndKeepsAnExistingPort(t *testing.T) {
	r := repo(t)
	first, err := worktree.New(r, "feat-a", "")
	if err != nil {
		t.Fatal(err)
	}
	again, err := worktree.New(r, "feat-a", "")
	if err != nil || again != first {
		t.Fatalf("reuse = %+v, %v; want %+v", again, err, first)
	}
	if err := os.WriteFile(filepath.Join(first.Path, ".env.local"), []byte("PORT=4000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	kept, err := worktree.New(r, "feat-a", "")
	if err != nil || kept.Port != 4000 {
		t.Fatalf("port = %d, %v; want 4000 kept", kept.Port, err)
	}
}

func TestPortsOfTasksAreDistinct(t *testing.T) {
	r := repo(t)
	seen := map[int]string{}
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p"} {
		task, err := worktree.New(r, n, "")
		if err != nil {
			t.Fatal(err)
		}
		if other, dup := seen[task.Port]; dup {
			t.Fatalf("%s and %s share port %d", n, other, task.Port)
		}
		seen[task.Port] = n
	}
}

func TestNewRefusesBadNamesAndBases(t *testing.T) {
	r := repo(t)
	for _, n := range []string{"", "..", "a/b", "-x", "a b"} {
		if _, err := worktree.New(r, n, ""); !errors.Is(err, worktree.ErrName) {
			t.Errorf("New(%q) error = %v, want ErrName", n, err)
		}
	}
	if _, err := worktree.New(r, "ok", "no-such-base"); !errors.Is(err, worktree.ErrBase) {
		t.Errorf("error = %v, want ErrBase", err)
	}
	if _, err := os.Stat(filepath.Join(r, ".worktrees", "ok")); err == nil {
		t.Error("a refused task left a directory behind")
	}
}

func TestNewFromInsideAWorktreeUsesTheMainCheckout(t *testing.T) {
	r := repo(t)
	a, err := worktree.New(r, "a", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := worktree.New(a.Path, "b", "main")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(r, ".worktrees", "b"); b.Path != want {
		t.Fatalf("path = %q, want %q", b.Path, want)
	}
}

func TestNewReusesAnExistingBranch(t *testing.T) {
	r := repo(t)
	git(t, r, "branch", "old")
	task, err := worktree.New(r, "old", "")
	if err != nil || task.Branch != "old" {
		t.Fatalf("New = %+v, %v", task, err)
	}
}

func TestListRecognizesWorktreesUnderWorktrees(t *testing.T) {
	r := repo(t)
	a, _ := worktree.New(r, "a", "")
	git(t, r, "worktree", "add", "-q", "-b", "elsewhere", filepath.Join(t.TempDir(), "x"))
	got, err := worktree.List(r)
	if err != nil || len(got) != 1 || got[0] != a {
		t.Fatalf("List = %+v, %v; want [%+v]", got, err, a)
	}
}

func TestRemoveRefusesADirtyTree(t *testing.T) {
	r := repo(t)
	a, _ := worktree.New(r, "a", "")
	write(t, filepath.Join(a.Path, "new.txt"), "x")
	if _, err := worktree.Remove(r, "a"); !errors.Is(err, worktree.ErrDirty) {
		t.Fatalf("error = %v, want ErrDirty", err)
	}
	if _, err := os.Stat(a.Path); err != nil {
		t.Fatal("a dirty worktree was removed")
	}
}

func TestRemoveDeletesAMergedBranchAndKeepsAnUnmergedOne(t *testing.T) {
	r := repo(t)
	a, _ := worktree.New(r, "merged", "")
	kept, err := worktree.Remove(r, "merged")
	if err != nil || kept {
		t.Fatalf("Remove = %v, %v; want the branch deleted", kept, err)
	}
	if _, err := os.Stat(a.Path); err == nil {
		t.Fatal("the worktree is still there")
	}
	if git(t, r, "branch", "--list", "merged") != "" {
		t.Fatal("the merged branch was kept")
	}

	u, _ := worktree.New(r, "unmerged", "")
	write(t, filepath.Join(u.Path, "b.txt"), "b")
	git(t, u.Path, "add", ".")
	git(t, u.Path, "commit", "-qm", "work")
	kept, err = worktree.Remove(r, "unmerged")
	if err != nil || !kept {
		t.Fatalf("Remove = %v, %v; want the branch kept", kept, err)
	}
	if git(t, r, "branch", "--list", "unmerged") == "" {
		t.Fatal("an unmerged branch was deleted")
	}
}

func TestRemoveUnknownTask(t *testing.T) {
	r := repo(t)
	if _, err := worktree.Remove(r, "ghost"); !errors.Is(err, worktree.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}
