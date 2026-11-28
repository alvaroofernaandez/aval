package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/skills"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

const (
	skillsUsage = "usage: aval skills [--json] [--project-dir <dir>] | new <name> [--project] | move <name> --to global|project | off <name> | on <name>"
	// skillsWindowDays is the span of transcripts counted as use.
	skillsWindowDays = 30
)

// skillsReport is what `aval skills --json` prints; the keys are the contract.
type skillsReport struct {
	WindowDays  int            `json:"window_days"`
	TotalTokens int            `json:"total_tokens"`
	Skills      []skills.Skill `json:"skills"`
}

// skillsCtx is the machine a skills command works on.
type skillsCtx struct {
	home, project string
	c             cmdIO
}

func (k skillsCtx) sources() skills.Sources {
	src := skills.Sources{Global: filepath.Join(k.home, ".claude", "skills")}
	if k.project != "" {
		src.Project = filepath.Join(k.project, ".claude", "skills")
	}
	src.Plugins = pluginSkillDirs(k.home)
	return src
}

func (k skillsCtx) userSettings() string { return filepath.Join(k.home, ".claude", "settings.json") }
func (k skillsCtx) projectSettings() string {
	return filepath.Join(k.project, ".claude", "settings.json")
}

// overrides merges the user settings with the project settings; the project wins.
func (k skillsCtx) overrides() skills.Overrides {
	ov := skills.Overrides{}
	paths := []string{k.userSettings()}
	if k.project != "" {
		paths = append(paths, k.projectSettings())
	}
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var s struct {
			Overrides map[string]string `json:"skillOverrides"`
		}
		if json.Unmarshal(raw, &s) == nil {
			for n, v := range s.Overrides {
				ov[n] = v
			}
		}
	}
	return ov
}

// pluginSkillDirs lists the skills directory of each installed plugin once.
func pluginSkillDirs(home string) []string {
	raw, err := os.ReadFile(filepath.Join(home, ".claude", "plugins", "installed_plugins.json"))
	if err != nil {
		return nil
	}
	var f struct {
		Plugins map[string][]struct {
			InstallPath string `json:"installPath"`
		} `json:"plugins"`
	}
	if json.Unmarshal(raw, &f) != nil {
		return nil
	}
	seen := map[string]bool{}
	var dirs []string
	for _, installs := range f.Plugins {
		for _, in := range installs {
			if d := filepath.Join(in.InstallPath, "skills"); in.InstallPath != "" && !seen[d] {
				seen[d] = true
				dirs = append(dirs, d)
			}
		}
	}
	sort.Strings(dirs)
	return dirs
}

// runSkills runs `aval skills`. Every subcommand but the listing changes one
// skill and nothing else.
func runSkills(args []string, c cmdIO) error {
	fs := newFlagSet("skills", c.stderr)
	asJSON := fs.Bool("json", false, "print the report as JSON")
	projectDir := fs.String("project-dir", "", "project whose skills to include (default: the current repository)")
	project := fs.Bool("project", false, "new: create the skill in the project")
	to := fs.String("to", "", "move: global or project")
	pos, flags := skillsSplit(args)
	if err := fs.Parse(flags); err != nil {
		return newUsage(skillsUsage)
	}
	home, err := userHomeDir(c.env)
	if err != nil {
		return fmt.Errorf("cannot determine home directory: %w", err)
	}
	k := skillsCtx{home: home, project: *projectDir, c: c}
	if k.project == "" {
		k.project = projectRoot()
	}
	if len(pos) == 0 {
		return k.list(*asJSON)
	}
	if len(pos) != 2 {
		return newUsage(skillsUsage)
	}
	switch pos[0] {
	case "new":
		return k.create(pos[1], *project)
	case "move":
		return k.move(pos[1], *to)
	case "off", "on":
		return k.toggle(pos[1], pos[0] == "off")
	}
	return newUsage(skillsUsage)
}

// skillsSplit separates the positional words from the flags, so a flag may
// follow the name.
func skillsSplit(args []string) (pos, flags []string) {
	valued := map[string]bool{"--project-dir": true, "-project-dir": true, "--to": true, "-to": true}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case len(a) > 0 && a[0] == '-':
			flags = append(flags, a)
			if valued[a] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		default:
			pos = append(pos, a)
		}
	}
	return pos, flags
}

func projectRoot() string {
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	if root, err := relayRoot(); err == nil {
		return root
	}
	return wd
}

func (k skillsCtx) discover() ([]skills.Skill, error) {
	found := skills.Discover(k.sources(), k.overrides())
	roots := []string{filepath.Join(k.home, ".claude", "projects")}
	calls, err := skills.CountCalls(roots, time.Now().AddDate(0, 0, -skillsWindowDays))
	if err != nil {
		return nil, err
	}
	for i := range found {
		found[i].Calls = calls[found[i].Name]
	}
	return found, nil
}

func (k skillsCtx) list(asJSON bool) error {
	found, err := k.discover()
	if err != nil {
		return err
	}
	rep := skillsReport{WindowDays: skillsWindowDays, Skills: found}
	for _, s := range found {
		if s.State != skills.Off {
			rep.TotalTokens += s.Tokens
		}
	}
	if asJSON {
		return writeJSON(k.c.stdout, rep)
	}
	ui, err := langOnlySettings(uiFlags{}, k.c.env)
	if err != nil {
		return err
	}
	tr := i18n.New(ui.Lang)
	rows := [][2]string{}
	for _, s := range found {
		rows = append(rows, [2]string{s.Name, tr.T("cli.skills.row", i18n.Args{
			"scope": string(s.Scope), "state": string(s.State), "tokens": s.Tokens, "calls": s.Calls,
		})})
	}
	rows = append(rows, [2]string{tr.T("cli.skills.total", nil), tr.T("cli.skills.total.value", i18n.Args{"tokens": rep.TotalTokens, "days": skillsWindowDays})})
	return writeRows(k.c.stdout, rows)
}

func (k skillsCtx) names() []string {
	var out []string
	for _, s := range skills.Discover(k.sources(), nil) {
		out = append(out, s.Name)
	}
	return out
}

func (k skillsCtx) create(name string, inProject bool) error {
	dir := k.sources().Global
	if inProject {
		if k.project == "" {
			return errors.New("no project to create the skill in")
		}
		dir = k.sources().Project
	}
	path, err := skills.New(dir, name, k.names())
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(k.c.stdout, path)
	return err
}

// find returns the skill with name, or an error when there is none.
func (k skillsCtx) find(name string) (skills.Skill, error) {
	for _, s := range skills.Discover(k.sources(), nil) {
		if s.Name == name {
			return s, nil
		}
	}
	return skills.Skill{}, fmt.Errorf("no skill named %q", name)
}

func (k skillsCtx) move(name, to string) error {
	s, err := k.find(name)
	if err != nil {
		return err
	}
	if s.Scope == skills.Plugin {
		return fmt.Errorf("%s belongs to a plugin and cannot be moved", name)
	}
	src := k.sources()
	var fromDir, toDir string
	switch to {
	case "global":
		fromDir, toDir = src.Project, src.Global
	case "project":
		fromDir, toDir = src.Global, src.Project
	default:
		return newUsage(skillsUsage)
	}
	if toDir == "" || filepath.Dir(s.Path) == filepath.Clean(toDir) || filepath.Dir(filepath.Dir(s.Path)) == filepath.Clean(toDir) {
		return fmt.Errorf("%s is already in the %s scope", name, to)
	}
	backup := filepath.Join(k.home, ".aval-backup", "skills", time.Now().UTC().Format("20060102T150405Z"))
	if err := skills.Move(name, fromDir, toDir, backup); err != nil {
		return err
	}
	_, err = fmt.Fprintf(k.c.stdout, "%s -> %s (backup %s)\n", name, filepath.Join(toDir, name), backup)
	return err
}

func (k skillsCtx) toggle(name string, off bool) error {
	s, err := k.find(name)
	if err != nil {
		return err
	}
	settings := k.userSettings()
	if s.Scope == skills.Project {
		settings = k.projectSettings()
	}
	changed, err := skills.SetOff(settings, name, off)
	if err != nil {
		return err
	}
	verb := map[bool]string{true: "off", false: "on"}[off]
	if !changed {
		verb += " (already)"
	}
	_, err = fmt.Fprintf(k.c.stdout, "%s: %s\n", name, verb)
	return err
}
