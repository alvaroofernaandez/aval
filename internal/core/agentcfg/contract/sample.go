package contract

import (
	"os"
	"path/filepath"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
)

// SampleT is the part of *testing.T Sample uses.
type SampleT interface {
	Helper()
	Fatal(args ...any)
	TempDir() string
}

// Sample is a config with one element of every capability, including ones a
// runtime may not express (a Notification hook, a model alias, permissions,
// a command with Claude-only front matter), for adapter tests.
func Sample(t SampleT) agentcfg.Config {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "aval-tdd")
	for name, body := range map[string]string{
		"SKILL.md":            "---\nname: aval-tdd\ndescription: RED first.\n---\nBody.\n",
		"references/level.md": "levels\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return agentcfg.Config{
		Rules:  []agentcfg.Rule{{ID: "agent-rules", Body: "## Rules\n\nStrict TDD."}},
		Skills: []agentcfg.Skill{{Name: "aval-tdd", Description: "RED first.", Dir: dir, Files: []string{"SKILL.md", "references/level.md"}}},
		Commands: []agentcfg.Command{
			{Name: "debug", Description: "Debug a log", ArgumentHint: "<log>", Body: "Debug `$ARGUMENTS`.\n",
				Raw: "---\ndescription: Debug a log\nargument-hint: <log>\n---\nDebug `$ARGUMENTS`.\n"},
			{Name: "ship", Description: "Ship it", Body: "Ship.\n",
				Raw: "---\ndescription: Ship it\nallowed-tools: Bash(git:*)\nmodel: opus\n---\nShip.\n"},
		},
		Agents: []agentcfg.Agent{{Name: "planner", File: "planner.md", Description: "Plans", Model: "opus", Body: "You plan.\n"}},
		Hooks: []agentcfg.HookGroup{
			{Event: "PreToolUse", Matcher: "Bash", Handlers: []agentcfg.HookHandler{{Type: "command", Command: "aval hook guard", Timeout: 5}}},
			{Event: "Notification", Handlers: []agentcfg.HookHandler{{Type: "command", Command: "aval hook notify"}}},
		},
		Permissions: agentcfg.Permissions{Deny: []string{"Read(~/.ssh/**)"}},
		MCP: agentcfg.MCP{
			Servers: []agentcfg.MCPServer{
				{Name: "docs", Command: "docs-mcp", Args: []string{"--stdio"}},
				{Name: "remote", URL: "https://x.example/mcp"},
			},
			Denied: []string{"evil"},
		},
	}
}
