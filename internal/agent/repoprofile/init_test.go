package repoprofile

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type approver bool

func (a approver) Approve(Plan) bool { return bool(a) }

func change(t *testing.T, p Plan, path string) Change {
	t.Helper()
	for _, c := range p.Changes {
		if c.Path == path {
			return c
		}
	}
	t.Fatalf("no change for %s in %+v", path, p.Changes)
	return Change{}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func goRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	w(t, filepath.Join(dir, "go.mod"), "module x\n")
	return dir
}

func TestProposeGoClaudeMd(t *testing.T) {
	dir := goRepo(t)
	p, err := Propose(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := change(t, p, "CLAUDE.md")
	for _, want := range []string{"`go test ./...`", "`go vet ./...`"} {
		if !strings.Contains(c.Add, want) || !strings.Contains(c.Diff, "+- Go "+strings.Split(want, " ")[1]) {
			t.Errorf("CLAUDE.md proposal lacks %s:\n%s", want, c.Diff)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "CLAUDE.md")); err == nil {
		t.Error("Propose wrote CLAUDE.md")
	}
}

func TestProposeCommandsPerStack(t *testing.T) {
	node := t.TempDir()
	w(t, filepath.Join(node, "package.json"), `{"scripts":{"test":"vitest"}}`)
	py := t.TempDir()
	w(t, filepath.Join(py, "requirements.txt"), "pytest\n")
	bodies := map[string]string{}
	for name, dir := range map[string]string{"node": node, "python": py, "go": goRepo(t)} {
		p, err := Propose(dir)
		if err != nil {
			t.Fatal(err)
		}
		bodies[name] = change(t, p, "CLAUDE.md").Add
	}
	want := map[string]string{"node": "`npm test`", "python": "`pytest`", "go": "`go test ./...`"}
	for name, cmd := range want {
		for other, body := range bodies {
			if has := strings.Contains(body, cmd); has != (other == name) {
				t.Errorf("%s CLAUDE.md contains %s = %v", other, cmd, has)
			}
		}
	}
}

func TestApplyDeclinedWritesNothing(t *testing.T) {
	dir := goRepo(t)
	p, _ := Propose(dir)
	written, err := Apply(dir, p, approver(false))
	if err != nil || len(written) != 0 {
		t.Fatalf("declined Apply = %v, %v", written, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("declined run left %d entries, want only go.mod", len(entries))
	}
	written, err = Apply(dir, p, approver(true))
	if err != nil || len(written) == 0 {
		t.Fatalf("approved Apply = %v, %v", written, err)
	}
	if !strings.Contains(read(t, dir, "CLAUDE.md"), "go test ./...") {
		t.Error("approved run did not write CLAUDE.md")
	}
}

func TestProposeExistingClaudeMdIsPatched(t *testing.T) {
	dir := goRepo(t)
	w(t, filepath.Join(dir, "CLAUDE.md"), "# mine\n")
	p, _ := Propose(dir)
	c := change(t, p, "CLAUDE.md")
	if !c.Exists || !strings.Contains(c.Diff, "+- Go test: `go test ./...`") || !strings.Contains(c.Diff, "@@ -1,0 +2,") {
		t.Errorf("not an append patch: %+v", c)
	}
	if _, err := Apply(dir, p, approver(true)); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "CLAUDE.md"); got != "# mine\n" {
		t.Errorf("existing CLAUDE.md was changed: %q", got)
	}
	if !strings.Contains(read(t, dir, "AGENTS.md"), "go test ./...") {
		t.Error("the new AGENTS.md was not written")
	}
}

func TestProposeWorktreeInclude(t *testing.T) {
	dir := goRepo(t)
	w(t, filepath.Join(dir, ".env"), "")
	w(t, filepath.Join(dir, ".env.example"), "")
	w(t, filepath.Join(dir, ".claude", "settings.local.json"), "{}")
	w(t, filepath.Join(dir, ".gitignore"), "node_modules/\n.claude/settings.local.json\n")
	p, _ := Propose(dir)
	if got := change(t, p, ".worktreeinclude").Add; got != ".env\n.claude/settings.local.json\n" {
		t.Errorf(".worktreeinclude = %q", got)
	}
	if !reflect.DeepEqual(p.Unignored, []string{".env"}) {
		t.Errorf("Unignored = %v, want [.env]", p.Unignored)
	}
	w(t, filepath.Join(dir, ".gitignore"), ".env*\n/.claude/\n")
	p, _ = Propose(dir)
	if len(p.Unignored) != 0 {
		t.Errorf("covered files still warned: %v", p.Unignored)
	}
}

func TestProposeTaskTemplate(t *testing.T) {
	p, _ := Propose(goRepo(t))
	c := change(t, p, "odd/tasks/template.md.tmpl")
	for _, want := range []string{"# ", "## Acceptance criteria", "## Tasks", "- [ ] **T1"} {
		if !strings.Contains(c.Add, want) {
			t.Errorf("template lacks %q", want)
		}
	}
	if ok, _ := filepath.Match("*.md", filepath.Base(c.Path)); ok {
		t.Error("the template would be read as an open plan")
	}
}

func TestInitIdempotent(t *testing.T) {
	dir := goRepo(t)
	w(t, filepath.Join(dir, ".env"), "")
	first, _ := Propose(dir)
	if _, err := Apply(dir, first, approver(true)); err != nil {
		t.Fatal(err)
	}
	second, _ := Propose(dir)
	written, err := Apply(dir, second, approver(true))
	if err != nil || len(written) != 0 || !second.Empty() {
		t.Errorf("second run is not a no-op: %+v, written %v, %v", second.Changes, written, err)
	}

	existing := goRepo(t)
	w(t, filepath.Join(existing, "CLAUDE.md"), "# mine\n")
	a, _ := Propose(existing)
	if _, err := Apply(existing, a, approver(true)); err != nil {
		t.Fatal(err)
	}
	b, _ := Propose(existing)
	if ca, cb := change(t, a, "CLAUDE.md"), change(t, b, "CLAUDE.md"); ca != cb || len(b.Changes) != 1 {
		t.Errorf("patch changed between runs:\n%+v\n%+v", a.Changes, b.Changes)
	}
}
