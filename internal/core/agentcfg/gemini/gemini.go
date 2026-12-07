// Package gemini is the Gemini CLI adapter of the agentcfg model. It renders a
// whole Gemini home (a .gemini directory; GEMINI_CLI_HOME is its parent):
//
//	GEMINI.md              the shared agent-rules block
//	settings.json          Native["gemini"], plus mcpServers, mcp.excluded, hooks
//	commands/<name>.toml   each command as a prompt
//	agents/<name>.md       each sub-agent
//	skills/<name>/...      each skill directory, byte for byte
//
// Permissions are reported, never rendered (Gemini uses a policy engine).
package gemini

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
)

// Name is the adapter's id and the key of its native settings.
const Name = "gemini"

// events maps the model's (Claude Code) hook events to Gemini's.
var events = map[string]string{
	"PreToolUse":       "BeforeTool",
	"PostToolUse":      "AfterTool",
	"UserPromptSubmit": "BeforeAgent",
	"Stop":             "AfterAgent",
	"SessionStart":     "SessionStart",
	"SessionEnd":       "SessionEnd",
	"Notification":     "Notification",
	"PreCompact":       "PreCompress",
}

// tools maps the model's tool names to Gemini's built-in tools.
var tools = map[string]string{
	"Bash": "run_shell_command", "Edit": "replace", "MultiEdit": "replace", "Write": "write_file",
	"Read": "read_file", "Glob": "glob", "Grep": "grep_search", "LS": "list_directory",
	"WebFetch": "web_fetch", "WebSearch": "google_web_search",
}

var plainName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Adapter renders a Gemini home.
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
	r.Files = append(r.Files, agentcfg.File{Path: "GEMINI.md", Data: agentcfg.RulesText(cfg, &r)})
	data, err := agentcfg.JSON(settings(cfg, &r))
	if err != nil {
		return r, err
	}
	r.Files = append(r.Files, agentcfg.File{Path: "settings.json", Data: data})
	agentcfg.MCPOutcomes(cfg, &r)
	r.Files = append(r.Files, commands(cfg, &r)...)
	r.Files = append(r.Files, agents(cfg, &r)...)
	skills, err := agentcfg.SkillFiles(cfg, &r, "skills")
	if err != nil {
		return r, err
	}
	r.Files = append(r.Files, skills...)
	r.LoseCapabilities(cfg, map[agentcfg.Capability]string{
		agentcfg.CapPermissions: "Gemini uses a policy engine, not allow/deny lists; aval does not generate policies",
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

// settings is Native["gemini"] with the model's MCP servers, the excluded list
// and the hooks written over it.
func settings(cfg agentcfg.Config, r *agentcfg.Rendered) map[string]any {
	out := map[string]any{}
	for k, v := range cfg.Native[Name] {
		out[k] = v
	}
	if servers := mcpServers(cfg.MCP); len(servers) > 0 {
		out["mcpServers"] = servers
	}
	if len(cfg.MCP.Denied) > 0 {
		mcp := map[string]any{}
		if cur, ok := out["mcp"].(map[string]any); ok {
			for k, v := range cur {
				mcp[k] = v
			}
		}
		mcp["excluded"] = cfg.MCP.Denied
		out["mcp"] = mcp
	}
	if groups := hookGroups(cfg, r); len(groups) > 0 {
		out["hooks"] = groups
	}
	return out
}

// mcpServers uses httpUrl (streamable HTTP) for a URL server.
func mcpServers(m agentcfg.MCP) map[string]any {
	out := map[string]any{}
	for _, s := range m.Allowed() {
		e := map[string]any{}
		if s.Command != "" {
			e["command"] = s.Command
		}
		if len(s.Args) > 0 {
			e["args"] = s.Args
		}
		if s.URL != "" {
			e["httpUrl"] = s.URL
		}
		out[s.Name] = e
	}
	return out
}

func hookGroups(cfg agentcfg.Config, r *agentcfg.Rendered) map[string][]any {
	out := map[string][]any{}
	perEvent := map[string]int{}
	for _, g := range cfg.Hooks {
		id := agentcfg.HookID(g.Event, perEvent[g.Event])
		perEvent[g.Event]++
		event, ok := events[g.Event]
		if !ok {
			r.Warn(id, agentcfg.CapHooks, "Gemini has no event for "+g.Event+"; not rendered")
			continue
		}
		var handlers []any
		for _, h := range g.Handlers {
			e := map[string]any{"type": h.Type, "command": h.Command}
			if h.Timeout > 0 {
				e["timeout"] = h.Timeout * 1000 // Gemini counts milliseconds
			}
			handlers = append(handlers, e)
		}
		group := map[string]any{"hooks": handlers}
		if g.Matcher != "" {
			group["matcher"] = g.Matcher // a source or notification type, not a tool
			if event == "BeforeTool" || event == "AfterTool" {
				group["matcher"] = matcher(g.Matcher, id, r)
			}
		}
		out[event] = append(out[event], group)
		r.Projected = append(r.Projected, id)
	}
	return out
}

// matcher renames the tools of an "A|B" matcher; an unknown name is kept and reported.
func matcher(m, id string, r *agentcfg.Rendered) string {
	parts := strings.Split(m, "|")
	for i, p := range parts {
		if name, ok := tools[p]; ok {
			parts[i] = name
		} else if plainName.MatchString(p) && !slices.Contains(slices.Collect(maps.Values(tools)), p) {
			r.Warn(id, agentcfg.CapHooks, "no Gemini tool is known for "+p+"; the matcher keeps it as written")
		}
	}
	return strings.Join(parts, "|")
}

func commands(cfg agentcfg.Config, r *agentcfg.Rendered) []agentcfg.File {
	var out []agentcfg.File
	for _, c := range cfg.Commands {
		id := "command." + c.Name
		prompt := strings.ReplaceAll(c.Body, "$ARGUMENTS", "{{args}}")
		data := fmt.Sprintf("description = %s\nprompt = %s\n", agentcfg.TOMLString(c.Description), agentcfg.TOMLText(prompt))
		out = append(out, agentcfg.File{Path: "commands/" + c.Name + ".toml", Data: []byte(data)})
		r.Projected = append(r.Projected, id)
		if dropped := agentcfg.DroppedKeys(c.Raw, "description"); len(dropped) > 0 {
			r.Warn(id, agentcfg.CapCommands, "a Gemini command reads only description and prompt; dropped "+strings.Join(dropped, ", "))
		}
	}
	return out
}

// agents renders sub-agents; Gemini loads them only with experimental.enableAgents.
func agents(cfg agentcfg.Config, r *agentcfg.Rendered) []agentcfg.File {
	var out []agentcfg.File
	for _, ag := range cfg.Agents {
		id := "agent." + ag.Name
		data := fmt.Sprintf("---\nname: %s\ndescription: %s\nkind: local\n---\n%s", agentcfg.YAMLScalar(ag.Name), agentcfg.YAMLScalar(ag.Description), ag.Body)
		out = append(out, agentcfg.File{Path: "agents/" + ag.Name + ".md", Data: []byte(data)})
		r.Projected = append(r.Projected, id)
		reason := "inert until experimental.enableAgents is set; aval leaves it off because Gemini then runs subagents in YOLO mode"
		if ag.Model != "" || len(ag.Skills) > 0 {
			reason += "; model and preloaded skills are Claude Code settings, dropped"
		}
		r.Warn(id, agentcfg.CapAgents, reason)
	}
	return out
}
