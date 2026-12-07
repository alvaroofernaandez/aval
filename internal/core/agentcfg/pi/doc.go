package pi

import "github.com/alvaroofernaandez/aval/internal/core/agentcfg"

// Doc implements agentcfg.Documented.
func (a *Adapter) Doc() agentcfg.Doc {
	return agentcfg.Doc{
		Checked: "documented Pi agent-directory format, pinned by the adapter tests",
		Notes: map[agentcfg.Capability]string{
			agentcfg.CapCommands:    "rendered as prompts; only the front matter Pi reads is kept",
			agentcfg.CapAgents:      "Pi has no subagent definitions",
			agentcfg.CapHooks:       "Pi hooks exist only as TypeScript extensions",
			agentcfg.CapPermissions: "Pi has no permission model",
		},
	}
}
