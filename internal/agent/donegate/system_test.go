package donegate

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func gitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = dir
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "first")
	return dir
}

func TestSystemGitDirtyAndSince(t *testing.T) {
	dir := gitRepo(t)
	g := SystemGit{}
	head, err := g.Head(dir)
	if err != nil || head == "" {
		t.Fatalf("head %q %v", head, err)
	}
	clean, err := g.Dirty(dir)
	if err != nil || len(clean) != 0 {
		t.Fatalf("clean tree: %v %v", clean, err)
	}
	_ = os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n// v2\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "sub dir"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "sub dir", "b.go"), []byte("package b\n"), 0o644)
	d1, err := g.Dirty(dir)
	if err != nil || len(d1) != 2 || d1["a.go"] == "" || d1["sub dir/b.go"] == "" {
		t.Fatalf("dirty = %v %v", d1, err)
	}
	_ = os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n// v3\n"), 0o644)
	d2, _ := g.Dirty(dir)
	if d1["a.go"] == d2["a.go"] {
		t.Error("the hash must change with the content")
	}

	for _, args := range [][]string{{"add", "."}, {"commit", "-q", "-m", "second"}} {
		c := exec.Command("git", args...)
		c.Dir = dir
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	since, err := g.Since(dir, head)
	if err != nil || !reflect.DeepEqual(since, []string{"a.go", "sub dir/b.go"}) {
		t.Fatalf("since = %v %v", since, err)
	}
}

func TestSystemGitOutsideARepoIsAnError(t *testing.T) {
	if _, err := (SystemGit{}).Dirty(t.TempDir()); err == nil {
		t.Fatal("want an error outside a repository")
	}
}

func TestExecRunner(t *testing.T) {
	r := ExecRunner{}
	dir := t.TempDir()
	res, err := r.Run(context.Background(), dir, []string{"go", "env", "GOOS"})
	if err != nil || !res.OK || res.Output == "" {
		t.Fatalf("ok run: %+v %v", res, err)
	}
	res, err = r.Run(context.Background(), dir, []string{"go", "vet", "./nope"})
	if err != nil || res.OK || res.Output == "" {
		t.Fatalf("failing run must be a failed Result, not an error: %+v %v", res, err)
	}
	if _, err = r.Run(context.Background(), dir, []string{"aval-no-such-tool-xyz"}); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("missing tool: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-ctx.Done()
	if _, err = r.Run(ctx, dir, []string{"go", "env", "GOOS"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expired ctx: %v", err)
	}
}
