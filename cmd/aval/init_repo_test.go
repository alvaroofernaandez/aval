package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/i18n"
)

func goDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func initRun(t *testing.T, dir, stdin string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errb bytes.Buffer
	err = runInit(args, dir, strings.NewReader(stdin), &out, &errb, i18n.New("en"))
	return out.String(), errb.String(), err
}

func entries(t *testing.T, dir string) int {
	t.Helper()
	e, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(e)
}

func TestInitDryRunShowsTheDiffAndWritesNothing(t *testing.T) {
	dir := goDir(t)
	out, _, err := initRun(t, dir, "y\n", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "+- Go test: `go test ./...`") {
		t.Errorf("the diff is not shown:\n%s", out)
	}
	if n := entries(t, dir); n != 1 {
		t.Errorf("dry run left %d entries, want only go.mod", n)
	}
}

func TestInitWritesOnlyAfterApproval(t *testing.T) {
	dir := goDir(t)
	for _, answer := range []string{"n\n", "\n", ""} {
		if _, _, err := initRun(t, dir, answer); err != nil {
			t.Fatal(err)
		}
		if n := entries(t, dir); n != 1 {
			t.Fatalf("answer %q wrote files", answer)
		}
	}
	if _, _, err := initRun(t, dir, "y\n"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"CLAUDE.md", "AGENTS.md", "odd/tasks/template.md.tmpl"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err != nil {
			t.Errorf("%s was not written: %v", f, err)
		}
	}
}

func TestInitTwiceChangesNothingTheSecondTime(t *testing.T) {
	dir := goDir(t)
	if _, _, err := initRun(t, dir, "y\n"); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	out, _, err := initRun(t, dir, "y\n")
	after, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if err != nil || !bytes.Equal(before, after) || strings.Contains(out, "+++") {
		t.Errorf("second run changed things: err %v\n%s", err, out)
	}
}

func TestInitKeepsAnExistingFileAndWarnsAboutUnignoredFiles(t *testing.T) {
	dir := goDir(t)
	for f, body := range map[string]string{"CLAUDE.md": "# mine\n", ".env": ""} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, errOut, err := initRun(t, dir, "y\n")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md")); string(got) != "# mine\n" {
		t.Errorf("CLAUDE.md was overwritten: %q", got)
	}
	if !strings.Contains(out, "--- a/CLAUDE.md") {
		t.Errorf("no patch proposed for CLAUDE.md:\n%s", out)
	}
	if !strings.Contains(errOut, ".env") {
		t.Errorf("no warning for the unignored .env: %q", errOut)
	}
}

func TestInitRejectsUnknownArguments(t *testing.T) {
	_, _, err := initRun(t, goDir(t), "", "--nope")
	var u *usageError
	if !errors.As(err, &u) {
		t.Errorf("err = %v, want a usageError", err)
	}
}
