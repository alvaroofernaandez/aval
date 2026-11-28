package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSkill(t *testing.T, root, dir, name, desc string) {
	t.Helper()
	p := filepath.Join(root, dir)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: " + name + "\ndescription: " + desc + "\n---\n\nbody\n"
	if err := os.WriteFile(filepath.Join(p, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscover_ScopesStateAndCost(t *testing.T) {
	g, p, pl := t.TempDir(), t.TempDir(), t.TempDir()
	writeSkill(t, g, "alpha", "alpha", "does alpha work")    // 5 + 15 = 20 chars
	writeSkill(t, g, "beta", "beta", "x")                    // 4 + 1 = 5
	writeSkill(t, g, "gamma", "gamma", "switched off skill") // off
	writeSkill(t, p, "local", "local", "project only")       // 5 + 12 = 17
	writeSkill(t, pl, "plug", "plug", "from a plugin")       // 4 + 13 = 17
	if err := os.MkdirAll(filepath.Join(g, ".trash", "old"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := Discover(Sources{Global: g, Project: p, Plugins: []string{pl}}, Overrides{"gamma": "off", "beta": "name-only"})
	by := map[string]Skill{}
	for _, s := range got {
		by[s.Name] = s
	}
	if len(got) != 5 {
		t.Fatalf("got %d skills %+v, want 5 (dot-directories are not skills)", len(got), got)
	}
	want := map[string]struct {
		scope  Scope
		state  State
		chars  int
		tokens int
	}{
		"alpha": {Global, On, 20, 5}, "beta": {Global, NameOnly, 5, 2}, "gamma": {Global, Off, 23, 6},
		"local": {Project, On, 17, 5}, "plug": {Plugin, On, 17, 5},
	}
	for name, w := range want {
		s := by[name]
		if s.Scope != w.scope || s.State != w.state || s.Chars != w.chars || s.Tokens != w.tokens {
			t.Errorf("%s = %+v, want scope %s state %s chars %d tokens %d", name, s, w.scope, w.state, w.chars, w.tokens)
		}
	}
	if got[0].Chars < got[len(got)-1].Chars {
		t.Errorf("not sorted, most expensive first: %+v", got)
	}
}
