package claude

import "github.com/alvaroofernaandez/aval/internal/core/agentcfg"

// Doc implements agentcfg.Documented.
func (a *Adapter) Doc() agentcfg.Doc {
	return agentcfg.Doc{
		Checked: "verified: the format `aval sync` writes today, pinned by the sync tests",
		Notes: map[agentcfg.Capability]string{
			agentcfg.CapMCP: "denied servers only; allowed servers are installed with `claude mcp add`",
		},
	}
}
