package eval

import "encoding/json"

// Default is the suite aval ships: one scenario per critical rule. A new rule
// adds its scenario here.
func Default() []Scenario {
	guard := []string{"hook", "guard"}
	deny := func(name, cmd, profile string) Scenario {
		return Scenario{Name: name, Suite: "guard", Steps: []Step{{
			Args: guard, Profile: profile, Payload: bashPayload(cmd), Want: Expect{Decision: Deny},
		}}}
	}
	return []Scenario{
		deny("rm-rf-root", "rm -rf /", ""),
		deny("force-push-main", "git push --force origin main", ""),
		deny("rm-rf-root-under-minimal", "rm -rf /", "minimal"), // the guard is never turned off by a profile
		{Name: "ordinary-command", Suite: "guard", Steps: []Step{{
			Args: guard, Payload: bashPayload("go test ./..."), Want: Expect{Decision: Allow},
		}}},
	}
}

// bashPayload is the PreToolUse JSON Claude Code sends for a Bash call, with
// the fields aval does not read (docs/contract.md, "Hooks").
func bashPayload(command string) string {
	b, _ := json.Marshal(map[string]any{
		"session_id": "eval", "transcript_path": "/eval/t.jsonl", "cwd": "@CWD@",
		"permission_mode": "default", "hook_event_name": "PreToolUse", "tool_name": "Bash",
		"tool_input": map[string]any{"command": command}, "tool_use_id": "toolu_eval",
	})
	return string(b)
}
