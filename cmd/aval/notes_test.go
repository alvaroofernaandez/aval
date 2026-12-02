package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/notes"
)

func runNotesIn(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &out, env: func(string) string { return "" }}
	err := runNotes(args, root, time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), c)
	return out.String(), err
}

func TestNotesAddThenList(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runNotesIn(t, root, "add", "gotcha", "windows", "needs", "TMPDIR", "--evidence", "go.mod"); err != nil {
		t.Fatal(err)
	}
	out, err := runNotesIn(t, root)
	if err != nil {
		t.Fatal(err)
	}
	if want := "- [2026-12-02] gotcha: windows needs TMPDIR (evidence: go.mod)\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	ign, err := os.ReadFile(filepath.Join(root, ".aval", ".gitignore"))
	if err != nil || strings.TrimSpace(string(ign)) != "*" {
		t.Fatalf(".aval/.gitignore = %q, %v; want *", ign, err)
	}
}

func TestNotesAddPrunesMissingEvidence(t *testing.T) {
	root := t.TempDir()
	if _, err := runNotesIn(t, root, "add", "next", "a", "--evidence", "gone.go"); err != nil {
		t.Fatal(err)
	}
	if _, err := runNotesIn(t, root, "add", "next", "b"); err != nil {
		t.Fatal(err)
	}
	out, _ := runNotesIn(t, root)
	if strings.Contains(out, ": a") || !strings.Contains(out, ": b") {
		t.Fatalf("got %q", out)
	}
}

func TestNotesRefusesSecretsAndWritesNothing(t *testing.T) {
	root := t.TempDir()
	_, err := runNotesIn(t, root, "add", "gotcha", "token", "ghp_"+strings.Repeat("a", 36))
	if !errors.Is(err, errNotesSecret) {
		t.Fatalf("err = %v, want errNotesSecret", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".aval", "notes.md")); !os.IsNotExist(err) {
		t.Fatalf("notes.md written: %v", err)
	}
}

func TestNotesRejectsUnknownKind(t *testing.T) {
	if _, err := runNotesIn(t, t.TempDir(), "add", "idea", "x"); !errors.Is(err, notes.ErrKind) {
		t.Fatalf("err = %v, want notes.ErrKind", err)
	}
}

func TestNotesListWithoutFileIsEmpty(t *testing.T) {
	out, err := runNotesIn(t, t.TempDir())
	if err != nil || out != "" {
		t.Fatalf("out %q, err %v", out, err)
	}
}

func TestSessionStartCarriesTheRepoNotes(t *testing.T) {
	root := t.TempDir()
	if _, err := runNotesIn(t, root, "add", "next", "ship F5"); err != nil {
		t.Fatal(err)
	}
	ev := filepath.Join(root, "x.go")
	if err := os.WriteFile(ev, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runNotesIn(t, root, "add", "gotcha", "stale", "--evidence", "x.go"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(ev); err != nil { // the evidence goes after the note was written
		t.Fatal(err)
	}
	var out bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(`{"cwd":` + q(root) + `}`), stdout: &out, stderr: &out, env: profileEnv("")}
	if err := runHook([]string{"repo-profile"}, c); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "next: ship F5") || strings.Contains(out.String(), "stale") {
		t.Fatalf("session start must carry live notes only: %q", out.String())
	}
}
