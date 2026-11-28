package skills

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestNew_WritesALintedTemplate(t *testing.T) {
	dir := t.TempDir()
	path, err := New(dir, "release-notes", nil)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "release-notes", "SKILL.md") {
		t.Fatalf("path %q", path)
	}
	if err := Lint(path); err != nil {
		t.Fatalf("template does not pass its own lint: %v", err)
	}
	fm, _ := Frontmatter(path)
	if fm["name"] != "release-notes" {
		t.Fatalf("frontmatter %v", fm)
	}
}

func TestNew_RejectsInvalidAndDuplicateNames(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"", "Upper", "has space", "-lead", "trail-", "a--b", "../escape", "dot.name"} {
		if _, err := New(dir, bad, nil); !errors.Is(err, ErrInvalidName) {
			t.Errorf("New(%q) = %v, want ErrInvalidName", bad, err)
		}
	}
	if _, err := New(dir, "taken", []string{"taken"}); !errors.Is(err, ErrDuplicate) {
		t.Errorf("a name used in another scope: %v, want ErrDuplicate", err)
	}
	if _, err := New(dir, "fresh", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := New(dir, "fresh", nil); !errors.Is(err, ErrDuplicate) {
		t.Errorf("the same folder again: %v, want ErrDuplicate", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("rejected names left folders behind: %v", entries)
	}
}

func TestLint_Failures(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"nodesc":    "---\nname: nodesc\n---\n",
		"mismatch":  "---\nname: other\ndescription: Use when testing\n---\n",
		"notrigger": "---\nname: notrigger\ndescription: A skill without any hint\n---\n",
	}
	for folder, body := range cases {
		p := filepath.Join(dir, folder)
		_ = os.MkdirAll(p, 0o755)
		_ = os.WriteFile(filepath.Join(p, "SKILL.md"), []byte(body), 0o644)
		if err := Lint(filepath.Join(p, "SKILL.md")); !errors.Is(err, ErrLint) {
			t.Errorf("%s: %v, want ErrLint", folder, err)
		}
	}
}
