package lint

import (
	"encoding/json"
	"slices"
)

// checkMCP: the files that declare MCP servers (.mcp.json, mcp.json,
// opencode.json) must be valid JSON and every server needs a command or url.
func checkMCP(in Input) ([]Finding, int) {
	files := in.named(".mcp.json", "mcp.json", "opencode.json")
	var out []Finding
	for _, p := range files {
		b, bad := in.read(p)
		if bad != nil {
			out = append(out, bad...)
			continue
		}
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(b, &doc); err != nil {
			out = append(out, Finding{Path: p, Ref: "json", Message: "invalid JSON: " + err.Error()})
			continue
		}
		for _, key := range []string{"mcpServers", "mcp"} {
			raw, has := doc[key]
			if !has {
				continue
			}
			var servers map[string]map[string]json.RawMessage
			if err := json.Unmarshal(raw, &servers); err != nil {
				out = append(out, Finding{Path: p, Ref: key, Message: key + " must be an object of servers"})
				continue
			}
			names := make([]string, 0, len(servers))
			for n := range servers {
				names = append(names, n)
			}
			slices.Sort(names)
			for _, n := range names {
				_, cmd := servers[n]["command"]
				_, url := servers[n]["url"]
				if !cmd && !url {
					out = append(out, Finding{Path: p, Ref: n, Message: "server " + n + " has neither command nor url"})
				}
			}
		}
	}
	return out, len(files)
}
