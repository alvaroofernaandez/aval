package skills

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMove_CopiesVerifiesBacksUpAndRemoves(t *testing.T) {
	from, to, backup := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "run")
	put(t, filepath.Join(from, "alpha", "SKILL.md"), "main")
	put(t, filepath.Join(from, "alpha", "references", "deep", "r.md"), "ref")
	if err := Move("alpha", from, to, backup); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(to, "alpha", "SKILL.md")) != "main" || read(t, filepath.Join(to, "alpha", "references", "deep", "r.md")) != "ref" {
		t.Fatal("files missing in the target")
	}
	if read(t, filepath.Join(backup, "alpha", "references", "deep", "r.md")) != "ref" {
		t.Fatal("no backup of the source")
	}
	if _, err := os.Lstat(filepath.Join(from, "alpha")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still there: %v", err)
	}
}

func TestMove_CollisionTouchesNothing(t *testing.T) {
	from, to, backup := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "run")
	put(t, filepath.Join(from, "alpha", "SKILL.md"), "mine")
	put(t, filepath.Join(to, "alpha", "SKILL.md"), "theirs")
	if err := Move("alpha", from, to, backup); !errors.Is(err, ErrCollision) {
		t.Fatalf("err %v, want ErrCollision", err)
	}
	if read(t, filepath.Join(from, "alpha", "SKILL.md")) != "mine" || read(t, filepath.Join(to, "alpha", "SKILL.md")) != "theirs" {
		t.Fatal("a collision changed a file")
	}
	if _, err := os.Stat(backup); err == nil {
		t.Fatal("a collision left a backup")
	}
}

func TestMove_SymlinkedSourceRemovesTheLinkNotTheTarget(t *testing.T) {
	repo, from, to, backup := t.TempDir(), t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "run")
	put(t, filepath.Join(repo, "alpha", "SKILL.md"), "main")
	if err := os.Symlink(filepath.Join(repo, "alpha"), filepath.Join(from, "alpha")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if err := Move("alpha", from, to, backup); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(to, "alpha", "SKILL.md")) != "main" {
		t.Fatal("content not copied through the link")
	}
	if read(t, filepath.Join(repo, "alpha", "SKILL.md")) != "main" {
		t.Fatal("the link target was deleted")
	}
	if _, err := os.Lstat(filepath.Join(from, "alpha")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("link still there: %v", err)
	}
}

func TestMove_MissingSource(t *testing.T) {
	if err := Move("ghost", t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "run")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err %v, want a not-exist error", err)
	}
}
