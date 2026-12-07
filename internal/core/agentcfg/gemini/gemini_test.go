package gemini_test

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
	"github.com/alvaroofernaandez/aval/internal/core/agentcfg/contract"
	"github.com/alvaroofernaandez/aval/internal/core/agentcfg/gemini"
)

func render(t *testing.T, cfg agentcfg.Config) (agentcfg.Rendered, map[string]string) {
	t.Helper()
	r, err := gemini.New().Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range r.Files {
		files[f.Path] = string(f.Data)
	}
	return r, files
}

func settings(t *testing.T, files map[string]string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(files["settings.json"]), &m); err != nil {
		t.Fatalf("settings.json = %q: %v", files["settings.json"], err)
	}
	return m
}

func warned(r agentcfg.Rendered, id, word string) bool {
	for _, w := range r.Warnings {
		if w.ID == id && strings.Contains(w.Reason, word) {
			return true
		}
	}
	return false
}

func TestRenderLaysOutAGeminiHome(t *testing.T) {
	_, files := render(t, contract.Sample(t))
	var paths []string
	for p := range files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	want := []string{"GEMINI.md", "agents/planner.md", "commands/debug.toml", "commands/ship.toml", "settings.json",
		"skills/aval-tdd/SKILL.md", "skills/aval-tdd/references/level.md"}
	if !slices.Equal(paths, want) {
		t.Fatalf("files = %v\nwant    %v", paths, want)
	}
	if files["GEMINI.md"] != "## Rules\n\nStrict TDD.\n" {
		t.Errorf("GEMINI.md = %q", files["GEMINI.md"])
	}
}

func TestCommandIsATOMLPromptWithGeminiArgs(t *testing.T) {
	_, files := render(t, contract.Sample(t))
	want := "description = \"Debug a log\"\nprompt = \"\"\"\nDebug `{{args}}`.\n\"\"\"\n"
	if files["commands/debug.toml"] != want {
		t.Errorf("debug.toml = %q\nwant        %q", files["commands/debug.toml"], want)
	}
}

func TestMCPServersAndTheExcludedList(t *testing.T) {
	_, files := render(t, contract.Sample(t))
	got := settings(t, files)
	want := map[string]any{
		"docs":   map[string]any{"command": "docs-mcp", "args": []any{"--stdio"}},
		"remote": map[string]any{"httpUrl": "https://x.example/mcp"},
	}
	if !reflect.DeepEqual(got["mcpServers"], want) {
		t.Errorf("mcpServers = %v, want %v", got["mcpServers"], want)
	}
	if !reflect.DeepEqual(got["mcp"], map[string]any{"excluded": []any{"evil"}}) {
		t.Errorf("mcp = %v, want the denied server excluded", got["mcp"])
	}
}

// Claude's events and tool names become Gemini's; timeouts are milliseconds.
func TestHooksUseGeminiEventsAndToolNames(t *testing.T) {
	r, files := render(t, contract.Sample(t))
	want := map[string]any{
		"BeforeTool": []any{map[string]any{"matcher": "run_shell_command", "hooks": []any{
			map[string]any{"type": "command", "command": "aval hook guard", "timeout": float64(5000)}}}},
		"Notification": []any{map[string]any{"hooks": []any{
			map[string]any{"type": "command", "command": "aval hook notify"}}}},
	}
	if got := settings(t, files)["hooks"]; !reflect.DeepEqual(got, want) {
		t.Errorf("hooks = %v\nwant    %v", got, want)
	}
	if !slices.Contains(r.Projected, "hook.PreToolUse.0") || !slices.Contains(r.Projected, "hook.Notification.0") {
		t.Errorf("projected = %v", r.Projected)
	}
}

func TestAnUnknownToolNameInAMatcherIsReported(t *testing.T) {
	cfg := contract.Sample(t)
	cfg.Hooks[0].Matcher = "Bash|Task"
	r, files := render(t, cfg)
	if !warned(r, "hook.PreToolUse.0", "Task") {
		t.Errorf("warnings = %v, want one naming Task", r.Warnings)
	}
	hooks := settings(t, files)["hooks"].(map[string]any)["BeforeTool"].([]any)[0].(map[string]any)
	if hooks["matcher"] != "run_shell_command|Task" {
		t.Errorf("matcher = %v", hooks["matcher"])
	}
}

func TestAgentIsInertUntilTheFlagIsSet(t *testing.T) {
	r, files := render(t, contract.Sample(t))
	want := "---\nname: planner\ndescription: Plans\nkind: local\n---\nYou plan.\n"
	if files["agents/planner.md"] != want {
		t.Errorf("planner.md = %q\nwant        %q", files["agents/planner.md"], want)
	}
	if !warned(r, "agent.planner", "enableAgents") || !warned(r, "agent.planner", "model") {
		t.Errorf("warnings = %v, want the flag and the dropped model", r.Warnings)
	}
}

func TestNativeSettingsAreKept(t *testing.T) {
	cfg := contract.Sample(t)
	cfg.Native = map[string]map[string]any{gemini.Name: {"ui": map[string]any{"theme": "dark"}, "mcp": map[string]any{"allowed": []any{"docs"}}}}
	_, files := render(t, cfg)
	got := settings(t, files)
	if !reflect.DeepEqual(got["ui"], map[string]any{"theme": "dark"}) {
		t.Errorf("ui = %v", got["ui"])
	}
	if !reflect.DeepEqual(got["mcp"], map[string]any{"allowed": []any{"docs"}, "excluded": []any{"evil"}}) {
		t.Errorf("mcp = %v, want the native keys merged with excluded", got["mcp"])
	}
}

func TestLossesAreReported(t *testing.T) {
	r, _ := render(t, contract.Sample(t))
	for id, word := range map[string]string{
		"permission.deny.Read(~/.ssh/**)": "policy",
		"command.ship":                    "allowed-tools",
		"command.debug":                   "argument-hint",
	} {
		if !warned(r, id, word) {
			t.Errorf("%s: no warning mentioning %q in %v", id, word, r.Warnings)
		}
	}
}

// A SessionStart matcher names a source, not a tool: no tool-name warning.
func TestOnlyToolEventsAreCheckedForToolNames(t *testing.T) {
	cfg := contract.Sample(t)
	cfg.Hooks = []agentcfg.HookGroup{{Event: "SessionStart", Matcher: "clear",
		Handlers: []agentcfg.HookHandler{{Type: "command", Command: "x"}}}}
	r, _ := render(t, cfg)
	for _, w := range r.Warnings {
		if strings.HasPrefix(w.ID, "hook.") {
			t.Errorf("unexpected hook warning: %v", w)
		}
	}
}

func TestAdapterContract(t *testing.T) {
	contract.Run(t, gemini.New(), contract.Sample(t))
}

func TestAdapterContractOnTheRepo(t *testing.T) {
	cfg, err := agentcfg.Load(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	contract.Run(t, gemini.New(), cfg)
}
