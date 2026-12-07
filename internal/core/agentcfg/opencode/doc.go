package opencode

import "github.com/alvaroofernaandez/aval/internal/core/agentcfg"

// Doc implements agentcfg.Documented.
func (a *Adapter) Doc() agentcfg.Doc {
	return agentcfg.Doc{
		Checked: "UNVERIFIED: the OpenCode CLI is not installed here; built from its documented format and the repo's opencode.json",
		Notes: map[agentcfg.Capability]string{
			agentcfg.CapCommands:    "only description is carried over",
			agentcfg.CapAgents:      "rendered as subagents; model and skills are dropped",
			agentcfg.CapHooks:       "OpenCode hooks are TypeScript plugins; aval does not generate them",
			agentcfg.CapPermissions: "OpenCode has its own permission map; aval does not generate it",
		},
	}
}
