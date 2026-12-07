package codex

import "github.com/alvaroofernaandez/aval/internal/core/agentcfg"

// Doc implements agentcfg.Documented.
func (a *Adapter) Doc() agentcfg.Doc {
	return agentcfg.Doc{
		Checked: "verified against codex-cli 0.155.1: `codex mcp list` reads the rendered config.toml",
		Notes: map[agentcfg.Capability]string{
			agentcfg.CapCommands:    "Codex has no custom prompts in this version; commands become skills",
			agentcfg.CapAgents:      "role files keep name, description and instructions; model and skills are dropped",
			agentcfg.CapHooks:       "only the events Codex has (PreToolUse, PostToolUse, SessionStart, UserPromptSubmit, Stop, PermissionRequest)",
			agentcfg.CapPermissions: "Codex uses a sandbox mode and exec rules; aval does not generate them",
		},
	}
}
