// Package opencode is the OpenCode adapter of the agentcfg model. It renders
// the layout `aval install` links into ~/.config/opencode:
//
//	AGENTS.md              the shared agent-rules block
//	opencode.json          Native["opencode"] (config/opencode/opencode.json)
//	                       with the model's MCP servers merged into "mcp"
//	commands/<name>.md     each command
//	agents/<name>.md       each sub-agent, as a subagent
//	skills/<name>/...      each skill directory, byte for byte
//
// OpenCode hooks are TypeScript plugins and its permissions are its own
// "permission" map: neither is generated, so those elements are reported.
//
// UNVERIFIED: OpenCode is not installed where this was written; the format
// comes from its documentation and from the repo's existing config.
package opencode

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
)

const schema = "https://opencode.ai/config.json"

// Adapter renders an OpenCode config directory.
type Adapter struct{}

// New returns the adapter.
func New() *Adapter { return &Adapter{} }

// Name implements agentcfg.Adapter.
func (a *Adapter) Name() string { return agentcfg.OpenCode }

// Capabilities implements agentcfg.Adapter.
func (a *Adapter) Capabilities() agentcfg.Capabilities {
	return agentcfg.Capabilities{
		agentcfg.CapRules:       agentcfg.Full,
		agentcfg.CapSkills:      agentcfg.Full,
		agentcfg.CapCommands:    agentcfg.Partial,
		agentcfg.CapAgents:      agentcfg.Partial,
		agentcfg.CapHooks:       agentcfg.Unsupported,
		agentcfg.CapPermissions: agentcfg.Unsupported,
		agentcfg.CapMCP:         agentcfg.Full,
	}
}

// Render implements agentcfg.Adapter.
func (a *Adapter) Render(cfg agentcfg.Config) (agentcfg.Rendered, error) {
	var r agentcfg.Rendered
	r.Files = append(r.Files, agentcfg.File{Path: "AGENTS.md", Data: agentcfg.RulesText(cfg, &r)})
	data, err := agentcfg.JSON(config(cfg))
	if err != nil {
		return r, err
	}
	r.Files = append(r.Files, agentcfg.File{Path: "opencode.json", Data: data})
	agentcfg.MCPOutcomes(cfg, &r)
	r.Files = append(r.Files, commands(cfg, &r)...)
	r.Files = append(r.Files, agents(cfg, &r)...)
	skills, err := agentcfg.SkillFiles(cfg, &r, "skills")
	if err != nil {
		return r, err
	}
	r.Files = append(r.Files, skills...)
	r.LoseCapabilities(cfg, map[agentcfg.Capability]string{
		agentcfg.CapHooks:       "OpenCode hooks are TypeScript plugins (config/opencode/plugin); aval does not generate them",
		agentcfg.CapPermissions: "OpenCode has its own permission map; aval does not generate it from Claude Code rules",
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

// config is the native opencode.json with the model's servers in "mcp"; a
// denied server is removed from it.
func config(cfg agentcfg.Config) map[string]any {
	out := map[string]any{"$schema": schema}
	maps.Copy(out, cfg.Native[agentcfg.OpenCode])
	mcp := map[string]any{}
	if cur, ok := out["mcp"].(map[string]any); ok {
		maps.Copy(mcp, cur)
	}
	for _, d := range cfg.MCP.Denied {
		delete(mcp, d)
	}
	for _, s := range cfg.MCP.Allowed() {
		if s.URL != "" {
			mcp[s.Name] = map[string]any{"type": "remote", "url": s.URL}
		} else {
			mcp[s.Name] = map[string]any{"type": "local", "command": slices.Concat([]string{s.Command}, s.Args)}
		}
	}
	if len(mcp) > 0 {
		out["mcp"] = mcp
	}
	return out
}

func commands(cfg agentcfg.Config, r *agentcfg.Rendered) []agentcfg.File {
	var out []agentcfg.File
	for _, c := range cfg.Commands {
		id := "command." + c.Name
		data := c.Body
		if c.Description != "" {
			data = "---\ndescription: " + agentcfg.YAMLScalar(c.Description) + "\n---\n" + c.Body
		}
		out = append(out, agentcfg.File{Path: "commands/" + c.Name + ".md", Data: []byte(data)})
		r.Projected = append(r.Projected, id)
		if dropped := agentcfg.DroppedKeys(c.Raw, "description"); len(dropped) > 0 {
			r.Warn(id, agentcfg.CapCommands, "only description is carried over; dropped "+strings.Join(dropped, ", "))
		}
	}
	return out
}

func agents(cfg agentcfg.Config, r *agentcfg.Rendered) []agentcfg.File {
	var out []agentcfg.File
	for _, ag := range cfg.Agents {
		id := "agent." + ag.Name
		data := fmt.Sprintf("---\ndescription: %s\nmode: subagent\n---\n%s", agentcfg.YAMLScalar(ag.Description), ag.Body)
		out = append(out, agentcfg.File{Path: "agents/" + ag.Name + ".md", Data: []byte(data)})
		r.Projected = append(r.Projected, id)
		if ag.Model != "" || len(ag.Skills) > 0 {
			r.Warn(id, agentcfg.CapAgents, "model and preloaded skills are Claude Code settings; dropped")
		}
	}
	return out
}
