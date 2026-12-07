// Package lint checks the agent configuration of a folder (skills, hooks, MCP
// files, agent rules and the Markdown that links them) with small rules, in
// Go, offline. It replaces `npx agnix`: nothing here needs Node, and a check
// that cannot run is a finding, never a silent skip.
package lint

import (
	"io/fs"
	"path"
	"slices"
	"sort"
)

// Severity says whether a finding fails the run.
type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

// Finding is one problem: where it is and which rule found it.
type Finding struct {
	Rule     string   `json:"rule"`
	Severity Severity `json:"severity"`
	Path     string   `json:"path"`
	Line     int      `json:"line,omitempty"`
	// Ref is the offending token (a link target, a hook name, a server name),
	// or a fixed word for a file-level problem: "read", "json", "options".
	Ref     string `json:"ref,omitempty"`
	Message string `json:"message"`
}

// Options is what the rules cannot know without importing the program they
// describe: the aval commands and hook names, supplied by the caller.
type Options struct {
	Commands []string
	Hooks    []string
}

// Input is what a rule reads: the tree, its files (slash paths, sorted) and
// the options.
type Input struct {
	FS    fs.FS
	Files []string
	Opts  Options
}

// Rule is one check. Check returns its findings (Rule and Severity are filled
// in by Run) and how many files it inspected, so a rule that saw nothing
// cannot pass for a clean tree.
type Rule struct {
	ID       string
	Severity Severity
	Check    func(Input) (findings []Finding, checked int)
}

// Report is the outcome of one run.
type Report struct {
	Findings []Finding      `json:"findings"`
	Checked  map[string]int `json:"checked"`
}

// Errors counts the findings that fail the run.
func (r Report) Errors() int {
	n := 0
	for _, f := range r.Findings {
		if f.Severity == Error {
			n++
		}
	}
	return n
}

// Rules is the default set.
func Rules() []Rule {
	return []Rule{
		{ID: "skill-frontmatter", Severity: Error, Check: checkSkills},
		{ID: "md-links", Severity: Error, Check: checkLinks},
		{ID: "hook-commands", Severity: Error, Check: checkHooks},
		{ID: "mcp-json", Severity: Error, Check: checkMCP},
		{ID: "agent-rules-duplicates", Severity: Warning, Check: checkDuplicates},
	}
}

// Run applies the rules to the tree. Findings come back sorted by path and
// line; a folder that cannot be walked is an error finding of rule "walk".
func Run(fsys fs.FS, rules []Rule, opts Options) Report {
	files, found := walk(fsys)
	rep := Report{Checked: map[string]int{}}
	rep.Findings = append(rep.Findings, found...)
	in := Input{FS: fsys, Files: files, Opts: opts}
	for _, r := range rules {
		got, n := r.Check(in)
		for _, f := range got {
			f.Rule, f.Severity = r.ID, r.Severity
			rep.Findings = append(rep.Findings, f)
		}
		rep.Checked[r.ID] = n
	}
	sort.SliceStable(rep.Findings, func(i, j int) bool {
		a, b := rep.Findings[i], rep.Findings[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})
	return rep
}

// walk lists the files worth linting: everything but VCS data, vendored
// packages, test fixtures and the agent worktrees under .claude.
func walk(fsys fs.FS) (files []string, found []Finding) {
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			found = append(found, Finding{Rule: "walk", Severity: Error, Path: p, Ref: "walk", Message: err.Error()})
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			switch path.Base(p) {
			case ".git", "node_modules", "testdata":
				return fs.SkipDir
			}
			if p == ".claude/worktrees" {
				return fs.SkipDir
			}
			return nil
		}
		files = append(files, p)
		return nil
	})
	return files, found
}

// match returns the files whose slash path satisfies pred.
func (in Input) match(pred func(p string) bool) []string {
	var out []string
	for _, p := range in.Files {
		if pred(p) {
			out = append(out, p)
		}
	}
	return out
}

// named returns the files whose base name is one of names.
func (in Input) named(names ...string) []string {
	return in.match(func(p string) bool { return slices.Contains(names, path.Base(p)) })
}

// read loads a file; a failure is the finding to report instead of a skip.
func (in Input) read(p string) ([]byte, []Finding) {
	b, err := fs.ReadFile(in.FS, p)
	if err != nil {
		return nil, []Finding{{Path: p, Ref: "read", Message: "cannot read: " + err.Error()}}
	}
	return b, nil
}
