// Package skills inventories the skills an agent sees: where they live, what
// their always-loaded description costs and how often they were really used.
// It also creates, moves and switches them. A leaf: it imports nothing
// internal.
package skills

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Scope is where a skill lives.
type Scope string

const (
	Global  Scope = "global"
	Project Scope = "project"
	Plugin  Scope = "plugin"
)

// State is the effective state after skillOverrides.
type State string

const (
	On       State = "on"
	Off      State = "off"
	NameOnly State = "name-only"
)

// Skill is one skill as the agent sees it.
type Skill struct {
	Name   string `json:"name"`
	Scope  Scope  `json:"scope"`
	State  State  `json:"state"`
	Path   string `json:"path"`
	Chars  int    `json:"chars"`
	Tokens int    `json:"tokens"`
	Calls  int    `json:"calls"`
}

// Sources are the directories to read. A skills directory holds one folder
// per skill, each with a SKILL.md.
type Sources struct {
	Global  string   // ~/.claude/skills
	Project string   // <repo>/.claude/skills; empty outside a project
	Plugins []string // <install path>/skills of each installed plugin
}

// Overrides maps a skill name to "off", "name-only" or "on"; project settings
// are applied over user settings by the caller of Discover.
type Overrides map[string]string

// Discover lists the skills of src, the most expensive first.
func Discover(src Sources, ov Overrides) []Skill {
	var out []Skill
	out = append(out, readDir(src.Global, Global, ov)...)
	out = append(out, readDir(src.Project, Project, ov)...)
	for _, d := range src.Plugins {
		out = append(out, readDir(d, Plugin, ov)...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Chars != out[j].Chars {
			return out[i].Chars > out[j].Chars
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// readDir reads the skills of one directory. Dot-directories and "_name"
// support directories are not skills.
func readDir(dir string, scope Scope, ov Overrides) []Skill {
	if dir == "" {
		return nil
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Skill
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		fm, ok := Frontmatter(filepath.Join(path, "SKILL.md"))
		if !ok {
			continue
		}
		name := fm["name"]
		if name == "" {
			name = e.Name()
		}
		chars := len([]rune(name)) + len([]rune(fm["description"]))
		out = append(out, Skill{
			Name: name, Scope: scope, State: stateOf(ov, name, e.Name()), Path: path,
			Chars: chars, Tokens: Tokens(chars),
		})
	}
	return out
}

// stateOf is the effective state; a missing or unknown override means on.
func stateOf(ov Overrides, name, dir string) State {
	for _, k := range []string{name, dir} {
		switch State(ov[k]) {
		case Off:
			return Off
		case NameOnly:
			return NameOnly
		}
	}
	return On
}

// Frontmatter reads the flat key: value pairs of a SKILL.md YAML header; a
// folded or literal block is joined with spaces.
func Frontmatter(path string) (map[string]string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "---" {
		return nil, false
	}
	out := map[string]string{}
	key := ""
	for sc.Scan() {
		ln := sc.Text()
		if strings.TrimSpace(ln) == "---" {
			return out, true
		}
		key = addLine(out, key, ln)
	}
	return nil, false
}

// Tokens is the token estimate for chars, the unit `aval budget` uses.
func Tokens(chars int) int { return (chars + 3) / 4 }

// addLine records one header line in out and returns the key later indented
// lines continue.
func addLine(out map[string]string, key, ln string) string {
	if key != "" && (strings.HasPrefix(ln, " ") || strings.HasPrefix(ln, "\t")) {
		out[key] = strings.TrimSpace(out[key] + " " + strings.TrimSpace(ln))
		return key
	}
	k, v, ok := strings.Cut(ln, ":")
	if !ok {
		return ""
	}
	v = strings.TrimSpace(v)
	switch v {
	case ">", "|", ">-", "|-":
		v = ""
	}
	if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
		v = v[1 : len(v)-1]
	}
	key = strings.TrimSpace(k)
	out[key] = v
	return key
}
