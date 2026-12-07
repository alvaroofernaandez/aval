package lint

import (
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

// tree builds an in-memory folder from path -> content.
func tree(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for p, c := range files {
		m[p] = &fstest.MapFile{Data: []byte(c)}
	}
	return m
}

func lines(ls ...string) string { return strings.Join(ls, "\n") + "\n" }

// at lists "path:line" for the findings of one rule.
func at(r Report, rule string) []string {
	var out []string
	for _, f := range r.Findings {
		if f.Rule == rule {
			out = append(out, fmt.Sprintf("%s:%d", f.Path, f.Line))
		}
	}
	return out
}

// refs lists the Ref of the findings of one rule.
func refs(r Report, rule string) []string {
	var out []string
	for _, f := range r.Findings {
		if f.Rule == rule {
			out = append(out, f.Ref)
		}
	}
	return out
}

func eq(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got  %v\n want %v", what, got, want)
	}
}

func TestRunFillsRuleAndSeverityAndSortsFindings(t *testing.T) {
	t.Parallel()
	rule := Rule{ID: "x", Severity: Warning, Check: func(Input) ([]Finding, int) {
		return []Finding{{Path: "b", Line: 2}, {Path: "a", Line: 9}, {Path: "b", Line: 1}}, 3
	}}
	r := Run(tree(map[string]string{"f": ""}), []Rule{rule}, Options{})
	eq(t, "order", at(r, "x"), []string{"a:9", "b:1", "b:2"})
	if r.Findings[0].Severity != Warning {
		t.Errorf("severity = %q, want the rule's", r.Findings[0].Severity)
	}
	eq(t, "checked", r.Checked["x"], 3)
	eq(t, "a warning does not fail", r.Errors(), 0)
}

func TestErrorsCountsOnlyErrorSeverity(t *testing.T) {
	t.Parallel()
	rule := Rule{ID: "e", Severity: Error, Check: func(Input) ([]Finding, int) { return []Finding{{Path: "a"}, {Path: "b"}}, 2 }}
	warn := Rule{ID: "w", Severity: Warning, Check: func(Input) ([]Finding, int) { return []Finding{{Path: "a"}}, 1 }}
	eq(t, "errors", Run(tree(nil), []Rule{rule, warn}, Options{}).Errors(), 2)
}

func TestWalkSkipsVendoredAndGeneratedFolders(t *testing.T) {
	t.Parallel()
	bad := "no frontmatter\n"
	r := Run(tree(map[string]string{
		"skills/a/SKILL.md":                     bad,
		"node_modules/x/skills/b/SKILL.md":      bad,
		".git/skills/c/SKILL.md":                bad,
		"pkg/testdata/skills/d/SKILL.md":        bad,
		".claude/worktrees/w/skills/e/SKILL.md": bad,
		".claude/skills/f/SKILL.md":             bad,
	}), Rules(), Options{})
	eq(t, "only the live folders", at(r, "skill-frontmatter"), []string{".claude/skills/f/SKILL.md:1", "skills/a/SKILL.md:1"})
}

// failingFS opens every path fine except one, which fails.
type failingFS struct {
	fs.FS
	bad string
}

var errBoom = errors.New("boom")

func (f failingFS) Open(name string) (fs.File, error) {
	if name == f.bad {
		return nil, errBoom
	}
	return f.FS.Open(name)
}

func TestAnUnreadableFileIsAFindingNotASkip(t *testing.T) {
	t.Parallel()
	m := tree(map[string]string{"skills/a/SKILL.md": lines("---", "name: a", "description: d", "---")})
	r := Run(failingFS{m, "skills/a/SKILL.md"}, Rules(), Options{})
	eq(t, "unreadable", refs(r, "skill-frontmatter"), []string{"read"})
	eq(t, "it still counts as inspected", r.Checked["skill-frontmatter"], 1)
	eq(t, "fails the run", r.Errors(), 1)
}

func TestSkillFrontmatter(t *testing.T) {
	t.Parallel()
	r := Run(tree(map[string]string{
		"skills/ok/SKILL.md":       lines("---", "name: ok", "description: fine", "---", "# body"),
		"skills/folded/SKILL.md":   lines("---", "name: folded", "description: >", "  long text", "  more", "---"),
		"skills/quoted/SKILL.md":   lines("---", `name: "quoted"`, `description: "x"`, "---"),
		"skills/wrong/SKILL.md":    lines("---", "name: other", "description: d", "---"),
		"skills/nodesc/SKILL.md":   lines("---", "name: nodesc", "---"),
		"skills/nofm/SKILL.md":     lines("# hi"),
		"skills/empty/SKILL.md":    lines("---", "name: empty", `description: ""`, "---"),
		"skills/unclosed/SKILL.md": lines("---", "name: unclosed", "description: d"),
		"skills/noname/SKILL.md":   lines("---", "description: d", "---"),
	}), Rules(), Options{})
	eq(t, "findings", at(r, "skill-frontmatter"), []string{
		"skills/empty/SKILL.md:3",
		"skills/nodesc/SKILL.md:1",
		"skills/nofm/SKILL.md:1",
		"skills/noname/SKILL.md:1",
		"skills/unclosed/SKILL.md:1",
		"skills/wrong/SKILL.md:2",
	})
	eq(t, "checked", r.Checked["skill-frontmatter"], 9)
	for _, f := range r.Findings {
		if f.Rule == "skill-frontmatter" && f.Severity != Error {
			t.Errorf("%s: severity %q, want error", f.Path, f.Severity)
		}
	}
}
