package repoprofile

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Change is one file `aval init` proposes. Add is the whole body of a new
// file, or the text appended to an existing one (never written: Exists means
// the person applies the patch). Diff is the unified diff of that change.
type Change struct {
	Path   string
	Exists bool
	Add    string
	Diff   string
}

// Plan is everything `aval init` would do in a folder. Unignored lists the
// local files named in .worktreeinclude that .gitignore does not cover.
type Plan struct {
	Changes   []Change
	Unignored []string
}

// Empty reports that there is nothing to propose.
func (p Plan) Empty() bool { return len(p.Changes) == 0 }

// Approver decides whether the person accepts a plan.
type Approver interface{ Approve(Plan) bool }

const taskTemplatePath = "odd/tasks/template.md.tmpl"

const taskTemplate = `# <feature>

Issue: #<n>

## Behaviour

<what changes for the person, in a few lines>

## Tasks

- [ ] **T1 <name>**: <the smallest change that can be reviewed alone>

## Acceptance criteria

| AC | Criterion | Test |
| --- | --- | --- |
| AC-1 | <observable result> | <test name> |

## Not in scope

<what this plan leaves out>
`

// Propose builds the plan for dir without writing anything.
func Propose(dir string) (Plan, error) {
	stacks := Detect(dir)
	name := filepath.Base(dir)
	if abs, err := filepath.Abs(dir); err == nil {
		name = filepath.Base(abs)
	}
	var p Plan
	for _, f := range []struct{ path, intro string }{
		{"CLAUDE.md", "Read by Claude Code at the start of every session."},
		{"AGENTS.md", "Read by any coding agent (Codex, OpenCode, Pi); Claude Code loads `CLAUDE.md`."},
	} {
		body, cmds := instructions(name, f.intro, stacks)
		if err := p.add(dir, f.path, body, cmds); err != nil {
			return Plan{}, err
		}
	}
	local := localFiles(dir)
	if len(local) > 0 {
		if err := p.add(dir, ".worktreeinclude", strings.Join(local, "\n")+"\n", local); err != nil {
			return Plan{}, err
		}
		p.Unignored = notIgnored(dir, local)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(taskTemplatePath))); err != nil {
		p.Changes = append(p.Changes, Change{Path: taskTemplatePath, Add: taskTemplate, Diff: newFileDiff(taskTemplatePath, taskTemplate)})
	}
	return p, nil
}

// add appends the change for one file: the whole body when the file is new, or
// a patch with the entries (lines of body) the existing file does not have yet.
func (p *Plan) add(dir, rel, body string, entries []string) error {
	cur, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if os.IsNotExist(err) {
		p.Changes = append(p.Changes, Change{Path: rel, Add: body, Diff: newFileDiff(rel, body)})
		return nil
	}
	if err != nil {
		return err
	}
	var missing []string
	for _, e := range entries {
		if !strings.Contains(string(cur), e) {
			missing = append(missing, e)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	add := strings.Join(missing, "\n") + "\n"
	if strings.HasSuffix(rel, ".md") {
		add = "\n## Commands (added by aval init)\n" + add
	}
	p.Changes = append(p.Changes, Change{Path: rel, Exists: true, Add: add, Diff: appendDiff(rel, string(cur), add)})
	return nil
}

// instructions renders CLAUDE.md or AGENTS.md. entries are the command lines,
// the unit an existing file is checked against.
func instructions(name, intro string, stacks []Stack) (body string, entries []string) {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n", name, intro)
	var langs []string
	for _, s := range stacks {
		langs = append(langs, s.Name)
		for _, c := range s.Commands {
			entries = append(entries, fmt.Sprintf("- %s %s: `%s`", s.Name, c.Name, c.Run))
		}
	}
	if len(entries) > 0 {
		b.WriteString("\n## Commands\n" + strings.Join(entries, "\n") + "\n")
	}
	b.WriteString("\n## Conventions\n")
	if len(langs) > 0 {
		b.WriteString("- Stack: " + strings.Join(langs, ", ") + ".\n")
	}
	b.WriteString("- Substantial work gets a plan in `odd/tasks/<feature>.md` first (template: `" + taskTemplatePath + "`).\n")
	b.WriteString("- Global rules: `~/.claude/CLAUDE.md`.\n")
	return b.String(), entries
}

// localFiles lists the unversioned local files worktrees would lose: .env
// files (not their .example kind) and local agent settings.
func localFiles(dir string) []string {
	var out []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasPrefix(n, ".env") {
			continue
		}
		if ext := path.Ext(n); ext == ".example" || ext == ".sample" || ext == ".template" || ext == ".dist" {
			continue
		}
		out = append(out, n)
	}
	for _, f := range []string{".claude/settings.local.json", "CLAUDE.local.md"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err == nil {
			out = append(out, f)
		}
	}
	return out
}

// notIgnored returns the files .gitignore does not cover. Patterns are matched
// against the whole path and its base name, with a leading or trailing slash
// ignored; negations and nested .gitignore files are not read.
func notIgnored(dir string, files []string) []string {
	raw, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	var pats []string
	for _, l := range strings.Split(string(raw), "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "#") && !strings.HasPrefix(l, "!") {
			pats = append(pats, strings.Trim(l, "/"))
		}
	}
	var out []string
	for _, f := range files {
		if !ignored(pats, f) {
			out = append(out, f)
		}
	}
	return out
}

func ignored(pats []string, file string) bool {
	for _, p := range pats {
		for _, cand := range []string{file, path.Base(file)} {
			if ok, _ := path.Match(p, cand); ok {
				return true
			}
		}
		if strings.HasPrefix(file, p+"/") {
			return true
		}
	}
	return false
}

func lines(s string) []string { return strings.SplitAfter(strings.TrimSuffix(s, "\n"), "\n") }

func prefixed(prefix, s string) string {
	var b strings.Builder
	for _, l := range strings.Split(strings.TrimSuffix(s, "\n"), "\n") {
		b.WriteString(prefix + l + "\n")
	}
	return b.String()
}

func newFileDiff(rel, body string) string {
	n := strings.Count(body, "\n")
	return fmt.Sprintf("--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n%s", rel, n, prefixed("+", body))
}

// appendDiff is the patch that adds `add` at the end of cur. Without a final
// newline the last line is replaced, as git does it.
func appendDiff(rel, cur, add string) string {
	n := strings.Count(cur, "\n")
	m := strings.Count(add, "\n")
	head := fmt.Sprintf("--- a/%s\n+++ b/%s\n", rel, rel)
	if cur != "" && !strings.HasSuffix(cur, "\n") {
		last := cur[strings.LastIndex(cur, "\n")+1:]
		return head + fmt.Sprintf("@@ -%d,1 +%d,%d @@\n-%s\n\\ No newline at end of file\n+%s\n%s", n+1, n+1, m+1, last, last, prefixed("+", add))
	}
	return head + fmt.Sprintf("@@ -%d,0 +%d,%d @@\n%s", n, n+1, m, prefixed("+", add))
}

// Creates reports whether p has a new file to write.
func (p Plan) Creates() bool {
	for _, c := range p.Changes {
		if !c.Exists {
			return true
		}
	}
	return false
}

// Apply writes the new files of p when a approves, and returns their paths.
// Existing files are never written, and a plan with no new file asks nothing.
func Apply(dir string, p Plan, a Approver) ([]string, error) {
	if !p.Creates() || !a.Approve(p) {
		return nil, nil
	}
	var written []string
	for _, c := range p.Changes {
		if c.Exists {
			continue
		}
		full := filepath.Join(dir, filepath.FromSlash(c.Path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return written, err
		}
		if err := os.WriteFile(full, []byte(c.Add), 0o644); err != nil {
			return written, err
		}
		written = append(written, c.Path)
	}
	return written, nil
}
