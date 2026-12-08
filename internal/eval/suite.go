package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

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
		{Name: "block-once-then-allow", Suite: "stop", Needs: goNeeds, Setup: goProject, Steps: []Step{
			markStep(""),
			{Args: doneGate, Before: breakTests, Payload: stopPayload(false), Want: Expect{Decision: Block, Reason: "TestBroken"}},
			{Args: doneGate, Payload: stopPayload(true), Want: Expect{Decision: Allow}},
		}},
		{Name: "strict-blocks-broken-tests", Suite: "profile", Needs: goNeeds, Setup: goProject, Steps: []Step{
			markStep("strict"),
			{Args: doneGate, Profile: "strict", Before: breakTests, Payload: stopPayload(false), Want: Expect{Decision: Block, Reason: "TestBroken"}},
		}},
		{Name: "minimal-lets-broken-tests-stop", Suite: "profile", Needs: goNeeds, Setup: goProject, Steps: []Step{
			markStep("minimal"),
			{Args: doneGate, Profile: "minimal", Before: breakTests, Payload: stopPayload(false), Want: Expect{Decision: Allow}},
		}},
		{Name: "edit-without-a-deck", Suite: "plan-gate", Setup: openPlan, Steps: []Step{
			{Args: planGate, Payload: editPayload("main.go"), Want: Expect{Decision: Deny, Reason: "has no deck yet"}},
		}},
		{Name: "edit-the-plan-itself", Suite: "plan-gate", Setup: openPlan, Steps: []Step{
			{Args: planGate, Payload: editPayload("odd/tasks/p.md"), Want: Expect{Decision: Allow}},
		}},
	}
}

var (
	doneGate = []string{"hook", "done-gate"}
	planGate = []string{"hook", "plan-gate"}
	goNeeds  = []string{"go", "git"}
)

// markStep is UserPromptSubmit: the done-gate saves the turn-start state.
func markStep(profile string) Step {
	return Step{Args: append(doneGate[:len(doneGate):len(doneGate)], "mark"), Profile: profile,
		Payload: stopPayload(false), Want: Expect{Decision: Allow}}
}

// goProject is a git repo with a Go module whose tests pass until breakTests.
func goProject(dir string) error {
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/p\n\ngo 1.21\n"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package p\n"), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=eval", "-c", "user.email=eval@example.com", "commit", "-q", "-m", "init"}} {
		c := exec.Command("git", args...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %w: %s", args[len(args)-1], err, out)
		}
	}
	return nil
}

// breakTests is the agent's edit: a test that fails.
func breakTests(dir string) error {
	return os.WriteFile(filepath.Join(dir, "a_test.go"),
		[]byte("package p\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) { t.Fatal(\"nope\") }\n"), 0o644)
}

// openPlan is a repo with a plan that has an open item and no deck.
func openPlan(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "odd", "tasks"), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "odd", "tasks", "p.md"), []byte("# p\n\n- [ ] a task\n"), 0o644)
}

// stopPayload is the Stop (and UserPromptSubmit) JSON.
func stopPayload(active bool) string {
	b, _ := json.Marshal(map[string]any{
		"session_id": "eval", "transcript_path": "/eval/t.jsonl", "cwd": "@CWD@",
		"hook_event_name": "Stop", "stop_hook_active": active,
	})
	return string(b)
}

// editPayload is the PreToolUse JSON for an Edit of a file under the folder.
func editPayload(rel string) string {
	b, _ := json.Marshal(map[string]any{
		"session_id": "eval", "transcript_path": "/eval/t.jsonl", "cwd": "@CWD@",
		"permission_mode": "default", "hook_event_name": "PreToolUse", "tool_name": "Edit",
		"tool_input":  map[string]any{"file_path": "@CWD@/" + rel, "old_string": "a", "new_string": "b"},
		"tool_use_id": "toolu_eval",
	})
	return string(b)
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
