package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/agent/lessons"
)

// lessonEnv runs `aval lesson` in process against a scratch lessons folder.
type lessonEnv struct {
	t      *testing.T
	dir    string
	editor string // what the fake editor leaves in the file; "" leaves it as is
	edited string // the file the editor was given, as it opened
	envs   map[string]string
}

func newLessonEnv(t *testing.T) *lessonEnv {
	t.Helper()
	dir := t.TempDir()
	return &lessonEnv{t: t, dir: dir, envs: map[string]string{"AVAL_LESSONS_DIR": dir, "EDITOR": "fake-editor"}}
}

func (e *lessonEnv) run(args ...string) (string, error) {
	e.t.Helper()
	var out bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &out, env: func(k string) string { return e.envs[k] }}
	d := lessonDeps{edit: func(editor, path string) error {
		b, _ := os.ReadFile(path)
		e.edited = string(b)
		if e.editor == "" {
			return nil
		}
		return os.WriteFile(path, []byte(e.editor), 0o600)
	}}
	err := runLesson(args, c, d)
	return out.String(), err
}

func (e *lessonEnv) file(name, body string) string {
	e.t.Helper()
	p := filepath.Join(e.t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *lessonEnv) lesson(name string) string {
	b, _ := os.ReadFile(filepath.Join(e.dir, name+".md"))
	return string(b)
}

const payloadsOK = `[{"tool_name":"Bash","tool_input":{"command":"docker build ."}},{"tool_name":"Bash","tool_input":{"command":"ls"}}]`

func TestLessonAddWritesAValidLesson(t *testing.T) {
	e := newLessonEnv(t)
	body := e.file("b.md", "Use buildx.\n")
	out, err := e.run("add", "docker-new", "--commands", "^docker build", "--paths", "**/Dockerfile*", "--body-file", body)
	if err != nil {
		t.Fatal(err)
	}
	l, ok := lessons.Parse("docker-new", e.lesson("docker-new"))
	if !ok || l.Body != "Use buildx." || !l.Matches("/p/Dockerfile.dev", "") || !l.Matches("", "docker build .") {
		t.Fatalf("saved lesson is wrong: %q", e.lesson("docker-new"))
	}
	if !strings.Contains(out, "11 of 1200") {
		t.Errorf("output must report the size, got %q", out)
	}
}

func TestLessonAddRejectsWhatValidateRejects(t *testing.T) {
	cases := []struct {
		name string
		args []string
		body string
		want error
	}{
		{"long body", []string{"--paths", "**/*.go"}, strings.Repeat("x", lessons.MaxBody+1), lessons.ErrBodyTooLong},
		{"trivial glob", []string{"--paths", "**"}, "b", lessons.ErrTrivialTrigger},
		{"bad regex", []string{"--commands", "("}, "b", lessons.ErrBadRegex},
		{"no trigger", nil, "b", lessons.ErrNoTrigger},
	}
	for _, c := range cases {
		e := newLessonEnv(t)
		args := append([]string{"add", "x", "--body-file", e.file("b.md", c.body)}, c.args...)
		if _, err := e.run(args...); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
		if e.lesson("x") != "" {
			t.Errorf("%s: an invalid lesson was saved", c.name)
		}
	}
}

func TestLessonAddRejectsAnUnsafeName(t *testing.T) {
	e := newLessonEnv(t)
	_, err := e.run("add", "../evil", "--paths", "**/*.go", "--body-file", e.file("b.md", "b"))
	if !errors.Is(err, errLessonName) {
		t.Errorf("err = %v, want errLessonName", err)
	}
}

func TestLessonAddDoesNotOverwriteWithoutForce(t *testing.T) {
	e := newLessonEnv(t)
	body := e.file("b.md", "first")
	args := []string{"add", "x", "--paths", "**/*.go", "--body-file", body}
	if _, err := e.run(args...); err != nil {
		t.Fatal(err)
	}
	body2 := e.file("b2.md", "second")
	args2 := []string{"add", "x", "--paths", "**/*.go", "--body-file", body2}
	if _, err := e.run(args2...); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("err = %v, want fs.ErrExist", err)
	}
	if !strings.Contains(e.lesson("x"), "first") {
		t.Error("the existing lesson was overwritten")
	}
	if _, err := e.run(append(args2, "--force")...); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.lesson("x"), "second") {
		t.Error("--force must overwrite")
	}
}

func TestLessonAddOpensTheEditorWithATemplate(t *testing.T) {
	e := newLessonEnv(t)
	e.editor = "---\ntriggers:\n  - '**/*.tsx'\n---\nNo native selects.\n"
	if _, err := e.run("add", "ui", "--commands", "^pnpm dev"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.edited, "^pnpm dev") {
		t.Errorf("the template must carry the triggers given as flags, got %q", e.edited)
	}
	l, ok := lessons.Parse("ui", e.lesson("ui"))
	if !ok || l.Body != "No native selects." || !l.Matches("a.tsx", "") {
		t.Fatalf("saved = %q", e.lesson("ui"))
	}
}

func TestLessonAddEditorLeftUntouchedSavesNothing(t *testing.T) {
	e := newLessonEnv(t)
	if _, err := e.run("add", "ui"); !errors.Is(err, lessons.ErrNoTrigger) {
		t.Errorf("err = %v, want ErrNoTrigger", err)
	}
	if e.lesson("ui") != "" {
		t.Error("the untouched template was saved")
	}
}

func TestLessonAddNeedsAnEditorWhenThereIsNoBodyFile(t *testing.T) {
	e := newLessonEnv(t)
	delete(e.envs, "EDITOR")
	if _, err := e.run("add", "ui", "--paths", "**/*.go"); !errors.Is(err, errLessonNoEditor) {
		t.Errorf("err = %v, want errLessonNoEditor", err)
	}
}

func TestLessonAddTestsBeforeSaving(t *testing.T) {
	e := newLessonEnv(t)
	body := e.file("b.md", "b")
	onlyPositive := e.file("p.json", `{"tool_input":{"command":"docker build ."}}`)
	args := []string{"add", "d", "--commands", "^docker build", "--body-file", body}
	if _, err := e.run(append(args, "--payload", onlyPositive)...); !errors.Is(err, lessons.ErrNoNegative) {
		t.Fatalf("err = %v, want ErrNoNegative", err)
	}
	if e.lesson("d") != "" {
		t.Fatal("a lesson that fails its test was saved")
	}
	both := e.file("pn.json", payloadsOK)
	if _, err := e.run(append(args, "--payload", both)...); err != nil {
		t.Fatal(err)
	}
	if e.lesson("d") == "" {
		t.Error("a passing lesson was not saved")
	}
}

func TestLessonTestPrintsWhatFires(t *testing.T) {
	e := newLessonEnv(t)
	if _, err := e.run("add", "d", "--commands", "^docker build", "--body-file", e.file("b.md", "b")); err != nil {
		t.Fatal(err)
	}
	out, err := e.run("test", "d", "--payload", e.file("p.json", payloadsOK))
	if err != nil {
		t.Fatal(err)
	}
	want := "fires  docker build .\nquiet  ls\n1 fire, 1 quiet\n"
	if out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
	if _, err := e.run("test", "d", "--payload", e.file("n.json", `{"tool_input":{"command":"ls"}}`)); !errors.Is(err, lessons.ErrNoPositive) {
		t.Errorf("err = %v, want ErrNoPositive", err)
	}
}

func TestLessonTestUnknownLesson(t *testing.T) {
	e := newLessonEnv(t)
	if _, err := e.run("test", "nope", "--payload", e.file("p.json", payloadsOK)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want fs.ErrNotExist", err)
	}
}

func TestLessonList(t *testing.T) {
	e := newLessonEnv(t)
	for name, src := range map[string]string{
		"b-ui.md":  "---\ntriggers:\n  - \"**/*.tsx\"\n  - \"**/*.vue\"\ncommands:\n  - '^pnpm dev'\n---\nhello",
		"a-doc.md": "---\ncommands:\n  - '^docker'\n---\nñññ",
	} {
		if err := os.WriteFile(filepath.Join(e.dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := e.run("list")
	if err != nil {
		t.Fatal(err)
	}
	want := "a-doc  3/1200  commands: ^docker\n" +
		"b-ui   5/1200  paths: **/*.tsx, **/*.vue  commands: ^pnpm dev\n"
	if out != want {
		t.Errorf("output =\n%q\nwant\n%q", out, want)
	}
}

func TestLessonUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"nope"}, {"add"}, {"test", "x"}, {"add", "x", "--test"}} {
		e := newLessonEnv(t)
		var u *usageError
		if _, err := e.run(args...); !errors.As(err, &u) {
			t.Errorf("%v: err = %v, want a usage error", args, err)
		}
	}
}
