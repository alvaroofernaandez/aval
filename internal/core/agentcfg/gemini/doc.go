package gemini

import "github.com/alvaroofernaandez/aval/internal/core/agentcfg"

// Doc implements agentcfg.Documented.
func (a *Adapter) Doc() agentcfg.Doc {
	return agentcfg.Doc{
		Checked: "verified against gemini 0.34.0 (installed package: settings, commands, hooks); never run logged in",
		Notes: map[agentcfg.Capability]string{
			agentcfg.CapCommands:    "TOML prompts; only description and prompt are read, $ARGUMENTS becomes {{args}}",
			agentcfg.CapAgents:      "rendered but inert: Gemini loads them only with experimental.enableAgents, which runs subagents in YOLO mode, so aval leaves it off",
			agentcfg.CapHooks:       "events and tool names are renamed; a Claude Code event Gemini lacks is reported",
			agentcfg.CapPermissions: "Gemini uses a policy engine; aval does not generate policies",
		},
	}
}
