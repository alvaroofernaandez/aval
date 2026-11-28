package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/budget"
)

type skillsJSON struct {
	WindowDays  int `json:"window_days"`
	TotalTokens int `json:"total_tokens"`
	Skills      []struct {
		Name   string `json:"name"`
		Scope  string `json:"scope"`
		State  string `json:"state"`
		Chars  int    `json:"chars"`
		Tokens int    `json:"tokens"`
		Calls  int    `json:"calls"`
	} `json:"skills"`
}

func skillFile(t *testing.T, root, name, desc string) {
	t.Helper()
	writeFile(t, filepath.Join(root, name, "SKILL.md"), "---\nname: "+name+"\ndescription: "+desc+"\n---\nbody\n")
}

// skillsHome is a home with two global skills, one off through the user
// settings, one project skill, and a transcript with Skill calls.
func skillsHome(t *testing.T) (home, project string) {
	t.Helper()
	home, project = t.TempDir(), t.TempDir()
	skillFile(t, filepath.Join(home, ".claude", "skills"), "alpha", "does alpha work")
	skillFile(t, filepath.Join(home, ".claude", "skills"), "beta", "does beta work and more")
	skillFile(t, filepath.Join(project, ".claude", "skills"), "local", "project only")
	writeFile(t, filepath.Join(home, ".claude", "settings.json"), `{"skillOverrides":{"beta":"off"}}`)
	ts := time.Now().UTC().Add(-48 * time.Hour).Format(time.RFC3339)
	writeFile(t, filepath.Join(home, ".claude", "projects", "p", "s.jsonl"),
		`{"timestamp":"`+ts+`","message":{"content":[{"type":"tool_use","id":"u1","name":"Skill","input":{"skill":"alpha"}}]}}`+"\n"+
			`{"timestamp":"`+ts+`","message":{"content":[{"type":"tool_use","id":"u2","name":"Skill","input":{"skill":"alpha"}}]}}`+"\n")
	return home, project
}

func skillsCLI(t *testing.T, home string, args ...string) invocation {
	t.Helper()
	env := map[string]string{"HOME": home, "USERPROFILE": home, "AVAL_NO_UPDATE_CHECK": "1", "AVAL_LANG": "en"}
	return runIn(t, env, "", append([]string{"skills"}, args...)...)
}

func TestSkills_ListsScopeStateCostAndCalls(t *testing.T) {
	home, project := skillsHome(t)
	r := skillsCLI(t, home, "--json", "--project-dir", project)
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	var got skillsJSON
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("not JSON: %q", r.stdout)
	}
	by := map[string]int{}
	for i, s := range got.Skills {
		by[s.Name] = i
	}
	a, b, l := got.Skills[by["alpha"]], got.Skills[by["beta"]], got.Skills[by["local"]]
	if a.Scope != "global" || a.State != "on" || a.Calls != 2 || a.Chars != 20 || a.Tokens != 5 {
		t.Errorf("alpha %+v", a)
	}
	if b.State != "off" || l.Scope != "project" || l.Calls != 0 || got.WindowDays != 30 {
		t.Errorf("beta %+v, local %+v, window %d", b, l, got.WindowDays)
	}
	if got.TotalTokens != 5+5 { // alpha + local; the skill that is off costs nothing
		t.Errorf("total %d tokens, want 10", got.TotalTokens)
	}
}

func TestSkills_ProjectOverridesWinOverUser(t *testing.T) {
	home, project := skillsHome(t)
	writeFile(t, filepath.Join(project, ".claude", "settings.json"), `{"skillOverrides":{"alpha":"off"}}`)
	var got skillsJSON
	r := skillsCLI(t, home, "--json", "--project-dir", project)
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatal(err)
	}
	for _, s := range got.Skills {
		if s.Name == "alpha" && s.State != "off" {
			t.Errorf("alpha is %s, want off from the project settings", s.State)
		}
	}
}

func TestSkills_GlobalTotalMatchesBudget(t *testing.T) {
	home, project := skillsHome(t)
	var got skillsJSON
	r := skillsCLI(t, home, "--json", "--project-dir", project)
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatal(err)
	}
	chars := 0
	for _, s := range got.Skills {
		if s.Scope == "global" && s.State != "off" {
			chars += s.Chars
		}
	}
	rep, err := budget.Run(budget.Options{Home: home, SkipHooks: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range rep.Agents[0].Items {
		if it.Label == "skills" && it.Chars != chars {
			t.Fatalf("aval skills counts %d chars for the global skills, aval budget %d", chars, it.Chars)
		}
	}
}

func TestSkills_NewMoveOffOn(t *testing.T) {
	home, project := skillsHome(t)
	if r := skillsCLI(t, home, "new", "fresh", "--project-dir", project); r.code != 0 {
		t.Fatalf("new: exit %d, stderr %q", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "fresh", "SKILL.md")); err != nil {
		t.Fatal("new did not write the skill")
	}
	if r := skillsCLI(t, home, "new", "fresh", "--project-dir", project); r.code == 0 {
		t.Fatal("a duplicate name was accepted")
	}
	if r := skillsCLI(t, home, "move", "fresh", "--to", "project", "--project-dir", project); r.code != 0 {
		t.Fatalf("move: exit %d, stderr %q", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(project, ".claude", "skills", "fresh", "SKILL.md")); err != nil {
		t.Fatal("move did not reach the project")
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "fresh")); err == nil {
		t.Fatal("move left the source")
	}
	if r := skillsCLI(t, home, "off", "alpha"); r.code != 0 {
		t.Fatalf("off: exit %d, stderr %q", r.code, r.stderr)
	}
	raw, _ := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if !strings.Contains(string(raw), `"alpha": "off"`) {
		t.Fatalf("settings %s", raw)
	}
	if r := skillsCLI(t, home, "on", "alpha"); r.code != 0 {
		t.Fatalf("on: exit %d, stderr %q", r.code, r.stderr)
	}
	if r := skillsCLI(t, home, "off", "ghost"); r.code == 0 {
		t.Fatal("off accepted an unknown skill")
	}
}
