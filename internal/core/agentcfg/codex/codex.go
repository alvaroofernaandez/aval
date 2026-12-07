// Package codex is the Codex CLI adapter of the agentcfg model. It renders a
// whole Codex home (the CODEX_HOME of a run), so a run reads only what aval
// rendered:
//
//	AGENTS.md              the shared agent-rules block
//	config.toml            [mcp_servers.<name>], denied servers left out
//	hooks.json             the hook groups of the events Codex has
//	agents/<name>.toml     each sub-agent as a role file
//	skills/<name>/...      each skill directory, byte for byte
//	skills/<command>/      each command, as a skill (Codex has no custom prompts)
//
// Codex has no tool permission lists (it has a sandbox and exec rules), so
// permission elements are reported, never rendered.
package codex

import (
	"fmt"
	"slices"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
)

// Name is the adapter's id and the key of its native settings.
const Name = "codex"

// events are the hook events Codex 0.155 has that the model also names.
var events = []string{"PreToolUse", "PostToolUse", "SessionStart", "UserPromptSubmit", "Stop", "PermissionRequest"}

// Adapter renders a Codex home.
type Adapter struct{}

// New returns the adapter.
func New() *Adapter { return &Adapter{} }

// Name implements agentcfg.Adapter.
func (a *Adapter) Name() string { return Name }

// Capabilities implements agentcfg.Adapter.
func (a *Adapter) Capabilities() agentcfg.Capabilities {
	return agentcfg.Capabilities{
		agentcfg.CapRules:       agentcfg.Full,
		agentcfg.CapSkills:      agentcfg.Full,
		agentcfg.CapCommands:    agentcfg.Partial,
		agentcfg.CapAgents:      agentcfg.Partial,
		agentcfg.CapHooks:       agentcfg.Partial,
		agentcfg.CapPermissions: agentcfg.Unsupported,
		agentcfg.CapMCP:         agentcfg.Full,
	}
}

// Render implements agentcfg.Adapter.
func (a *Adapter) Render(cfg agentcfg.Config) (agentcfg.Rendered, error) {
	var r agentcfg.Rendered
	r.Files = append(r.Files, agentcfg.File{Path: "AGENTS.md", Data: agentcfg.RulesText(cfg, &r)})
	r.Files = append(r.Files, agentcfg.File{Path: "config.toml", Data: []byte(configTOML(cfg.MCP))})
	agentcfg.MCPOutcomes(cfg, &r)
	hooks, err := hooksJSON(cfg, &r)
	if err != nil {
		return r, err
	}
	r.Files = append(r.Files, hooks...)
	r.Files = append(r.Files, roles(cfg, &r)...)
	skills, err := agentcfg.SkillFiles(cfg, &r, "skills")
	if err != nil {
		return r, err
	}
	r.Files = append(r.Files, skills...)
	r.Files = append(r.Files, commandSkills(cfg, &r)...)
	r.LoseCapabilities(cfg, map[agentcfg.Capability]string{
		agentcfg.CapPermissions: "Codex has no tool permission lists (a sandbox mode and exec rules instead); aval does not generate them",
	})
	return r, nil
}

// Diff implements agentcfg.Adapter.
func (a *Adapter) Diff(target string, r agentcfg.Rendered) ([]agentcfg.Change, error) {
	return agentcfg.DiffFiles(target, r)
}

// Apply implements agentcfg.Adapter.
func (a *Adapter) Apply(target string, r agentcfg.Rendered, opt agentcfg.ApplyOptions) ([]agentcfg.Change, error) {
	return agentcfg.ApplyFiles(target, r, opt)
}

// configTOML is the [mcp_servers] part of config.toml, as `codex mcp add`
// writes it.
func configTOML(m agentcfg.MCP) string {
	var b strings.Builder
	for i, s := range m.Allowed() {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "[mcp_servers.%s]\n", agentcfg.TOMLKey(s.Name))
		if s.Command != "" {
			fmt.Fprintf(&b, "command = %s\n", agentcfg.TOMLString(s.Command))
		}
		if len(s.Args) > 0 {
			quoted := make([]string, len(s.Args))
			for i, a := range s.Args {
				quoted[i] = agentcfg.TOMLString(a)
			}
			fmt.Fprintf(&b, "args = [%s]\n", strings.Join(quoted, ", "))
		}
		if s.URL != "" {
			fmt.Fprintf(&b, "url = %s\n", agentcfg.TOMLString(s.URL))
		}
	}
	return b.String()
}

func hooksJSON(cfg agentcfg.Config, r *agentcfg.Rendered) ([]agentcfg.File, error) {
	byEvent := map[string][]map[string]any{}
	perEvent := map[string]int{}
	for _, g := range cfg.Hooks {
		id := agentcfg.HookID(g.Event, perEvent[g.Event])
		perEvent[g.Event]++
		if !slices.Contains(events, g.Event) {
			r.Warn(id, agentcfg.CapHooks, "Codex has no "+g.Event+" hook event; not rendered")
			continue
		}
		var handlers []map[string]any
		for _, h := range g.Handlers {
			e := map[string]any{"type": h.Type, "command": h.Command}
			if h.Timeout > 0 {
				e["timeout"] = h.Timeout
			}
			handlers = append(handlers, e)
		}
		group := map[string]any{"hooks": handlers}
		if g.Matcher != "" {
			group["matcher"] = g.Matcher
		}
		byEvent[g.Event] = append(byEvent[g.Event], group)
		r.Projected = append(r.Projected, id)
	}
	if len(byEvent) == 0 {
		return nil, nil
	}
	data, err := agentcfg.JSON(map[string]any{"hooks": byEvent})
	if err != nil {
		return nil, err
	}
	return []agentcfg.File{{Path: "hooks.json", Data: data}}, nil
}

// roles renders each sub-agent as <config>/agents/<name>.toml. The model alias
// and the preloaded skills are Claude Code's and mean nothing to Codex.
func roles(cfg agentcfg.Config, r *agentcfg.Rendered) []agentcfg.File {
	var out []agentcfg.File
	for _, ag := range cfg.Agents {
		id := "agent." + ag.Name
		data := fmt.Sprintf("name = %s\ndescription = %s\ndeveloper_instructions = %s\n",
			agentcfg.TOMLString(ag.Name), agentcfg.TOMLString(ag.Description), agentcfg.TOMLText(ag.Body))
		out = append(out, agentcfg.File{Path: "agents/" + ag.Name + ".toml", Data: []byte(data)})
		r.Projected = append(r.Projected, id)
		if ag.Model != "" || len(ag.Skills) > 0 {
			r.Warn(id, agentcfg.CapAgents, "model and preloaded skills are Claude Code settings; dropped from the Codex role file")
		}
	}
	return out
}

// commandSkills delivers each command as a skill, invoked as $name: Codex
// removed custom prompts. A command named like a skill is left out.
func commandSkills(cfg agentcfg.Config, r *agentcfg.Rendered) []agentcfg.File {
	var out []agentcfg.File
	for _, c := range cfg.Commands {
		id := "command." + c.Name
		if slices.ContainsFunc(cfg.Skills, func(s agentcfg.Skill) bool { return s.Name == c.Name }) {
			r.Warn(id, agentcfg.CapCommands, "a skill has the same name; the command is left out of skills/")
			continue
		}
		data := fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n%s", agentcfg.YAMLScalar(c.Name), agentcfg.YAMLScalar(c.Description), c.Body)
		out = append(out, agentcfg.File{Path: "skills/" + c.Name + "/SKILL.md", Data: []byte(data)})
		r.Projected = append(r.Projected, id)
		if dropped := agentcfg.DroppedKeys(c.Raw, "description", "name"); len(dropped) > 0 {
			r.Warn(id, agentcfg.CapCommands, "a Codex skill reads only name and description; dropped "+strings.Join(dropped, ", "))
		}
	}
	return out
}
