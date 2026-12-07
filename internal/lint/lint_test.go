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
	eq(t, "fails the run, once per rule that reads it", r.Errors(), 2)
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

func TestMarkdownLinks(t *testing.T) {
	t.Parallel()
	a := lines(
		"[ok](b.md) [dir](sub/) [anchor](#x) [web](https://x.y/z) [mail](mailto:a@b.c)", // 1
		"[bad](missing.md)",                       // 2
		"[frag](b.md#sec) [badfrag](gone.md#sec)", // 3
		"`[code](nope.md)`",                       // 4
		"```",                                     // 5
		"[fenced](nope2.md)",                      // 6
		"```",                                     // 7
		"[root](/docs/b.md) [rootbad](/nope3.md)",            // 8
		"[ref]: missing2.md",                                 // 9
		"[sp](my%20file.md) [t](b.md \"title\") [a](<b.md>)", // 10
		"![img](pic.png)",                                    // 11
	)
	r := Run(tree(map[string]string{
		"docs/a.md":       a,
		"docs/b.md":       "x\n",
		"docs/sub/x.md":   "x\n",
		"docs/my file.md": "x\n",
		"docs/pic.png":    "x",
		"x/testdata/z.md": "[bad](missing.md)\n",
		// Templates carry placeholders for the links of the file they make.
		"docs/assets/template.md": "[es](vX.Y.Z.es.md)\n",
		"docs/SKILL-TEMPLATE.md":  "[a](assets/)\n",
	}), Rules(), Options{})
	eq(t, "findings", at(r, "md-links"), []string{"docs/a.md:2", "docs/a.md:3", "docs/a.md:8", "docs/a.md:9"})
	eq(t, "refs", refs(r, "md-links"), []string{"missing.md", "gone.md#sec", "/nope3.md", "missing2.md"})
	eq(t, "checked", r.Checked["md-links"], 4)
}

const settings = `{
  "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [
    {"type": "command", "command": "a=\"$HOME/.local/bin/aval\"; [ -x \"$a\" ] && \"$a\" hook guard || true"},
    {"type": "command", "command": "\"$a\" hook nope"},
    {"type": "command", "command": "aval frobnicate --x"},
    {"type": "command", "command": "./scripts/missing.sh"},
    {"type": "command", "command": "./scripts/there.sh arg"},
    {"type": "command", "command": "echo hi"}
  ]}]},
  "statusLine": {"type": "command", "command": "\"$a\" statusline || echo claude"}
}`

func TestHookCommands(t *testing.T) {
	t.Parallel()
	opts := Options{Commands: []string{"hook", "statusline"}, Hooks: []string{"guard"}}
	r := Run(tree(map[string]string{
		"config/settings.json":       settings,
		"scripts/there.sh":           "#!/bin/sh\n",
		"other/settings.json":        "{not json",
		"pkg/testdata/settings.json": "{not json",
	}), Rules(), opts)
	eq(t, "refs", refs(r, "hook-commands"), []string{"nope", "frobnicate", "./scripts/missing.sh", "json"})
	eq(t, "checked", r.Checked["hook-commands"], 2)
}

func TestHookCommandsWithoutNamesIsAnErrorNotASkip(t *testing.T) {
	t.Parallel()
	r := Run(tree(map[string]string{"settings.json": `{"statusLine":{"command":"aval hook guard"}}`}), Rules(), Options{})
	eq(t, "refs", refs(r, "hook-commands"), []string{"options"})
	eq(t, "errors", r.Errors(), 1)
}

func TestMCPJSON(t *testing.T) {
	t.Parallel()
	r := Run(tree(map[string]string{
		".mcp.json":           `{"mcpServers":{"ok":{"command":"x"},"web":{"url":"https://x"},"bad":{}}}`,
		"sub/mcp.json":        `{"mcpServers": `,
		"notobj/mcp.json":     `{"mcpServers": []}`,
		"opencode.json":       `{"mcp":{"e":{"command":["engram"],"type":"local"},"r":{"type":"remote","url":"u"},"bad2":{"type":"local"}}}`,
		"plain/opencode.json": `{"model":"x"}`,
		"other.json":          `{broken`,
	}), Rules(), Options{})
	eq(t, "refs", refs(r, "mcp-json"), []string{"bad", "mcpServers", "bad2", "json"})
	eq(t, "checked", r.Checked["mcp-json"], 5)
}

func TestAgentRulesDuplicateSections(t *testing.T) {
	t.Parallel()
	r := Run(tree(map[string]string{
		"AGENTS.md":     lines("# T", "## A", "### X", "## B", "### X", "## A", "```", "## A", "```"),
		"sub/CLAUDE.md": lines("# T", "## A", "## A"),
		"README.md":     lines("# T", "## A", "## A"),
	}), Rules(), Options{})
	eq(t, "findings", at(r, "agent-rules-duplicates"), []string{"AGENTS.md:6", "sub/CLAUDE.md:3"})
	eq(t, "checked", r.Checked["agent-rules-duplicates"], 2)
	eq(t, "warnings do not fail", r.Errors(), 0)
	for _, f := range r.Findings {
		if f.Severity != Warning {
			t.Errorf("%s: severity %q, want warning", f.Path, f.Severity)
		}
	}
}
