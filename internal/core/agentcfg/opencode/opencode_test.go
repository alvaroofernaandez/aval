package opencode_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
	"github.com/alvaroofernaandez/aval/internal/core/agentcfg/contract"
	"github.com/alvaroofernaandez/aval/internal/core/agentcfg/opencode"
)

func render(t *testing.T, cfg agentcfg.Config) (agentcfg.Rendered, map[string]string) {
	t.Helper()
	r, err := opencode.New().Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range r.Files {
		files[f.Path] = string(f.Data)
	}
	return r, files
}

func warned(r agentcfg.Rendered, id, word string) bool {
	for _, w := range r.Warnings {
		if w.ID == id && strings.Contains(w.Reason, word) {
			return true
		}
	}
	return false
}

func TestRenderLaysOutAnOpenCodeDir(t *testing.T) {
	_, files := render(t, contract.Sample(t))
	var paths []string
	for p := range files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	want := []string{"AGENTS.md", "agents/planner.md", "commands/debug.md", "commands/ship.md", "opencode.json",
		"skills/aval-tdd/SKILL.md", "skills/aval-tdd/references/level.md"}
	if !slices.Equal(paths, want) {
		t.Fatalf("files = %v\nwant    %v", paths, want)
	}
	if files["AGENTS.md"] != "## Rules\n\nStrict TDD.\n" {
		t.Errorf("AGENTS.md = %q", files["AGENTS.md"])
	}
	if files["commands/debug.md"] != "---\ndescription: Debug a log\n---\nDebug `$ARGUMENTS`.\n" {
		t.Errorf("debug.md = %q", files["commands/debug.md"])
	}
	if files["agents/planner.md"] != "---\ndescription: Plans\nmode: subagent\n---\nYou plan.\n" {
		t.Errorf("planner.md = %q", files["agents/planner.md"])
	}
}

// The model's servers join the native mcp map in OpenCode's spelling; a denied
// server is removed from it.
func TestMCPServersJoinTheNativeOnes(t *testing.T) {
	cfg := contract.Sample(t)
	cfg.Native = map[string]map[string]any{agentcfg.OpenCode: {
		"model": "x/y",
		"mcp": map[string]any{
			"engram": map[string]any{"type": "local", "command": []any{"engram", "mcp"}},
			"evil":   map[string]any{"type": "local", "command": []any{"evil"}},
		},
	}}
	_, files := render(t, cfg)
	var got map[string]any
	if err := json.Unmarshal([]byte(files["opencode.json"]), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"engram": map[string]any{"type": "local", "command": []any{"engram", "mcp"}},
		"docs":   map[string]any{"type": "local", "command": []any{"docs-mcp", "--stdio"}},
		"remote": map[string]any{"type": "remote", "url": "https://x.example/mcp"},
	}
	if !reflect.DeepEqual(got["mcp"], want) {
		t.Errorf("mcp = %v\nwant  %v", got["mcp"], want)
	}
	if got["model"] != "x/y" {
		t.Errorf("model = %v, want the native key kept", got["model"])
	}
}

func TestLossesAreReported(t *testing.T) {
	r, _ := render(t, contract.Sample(t))
	for id, word := range map[string]string{
		"hook.PreToolUse.0":               "plugin",
		"permission.deny.Read(~/.ssh/**)": "permission",
		"agent.planner":                   "model",
		"command.ship":                    "allowed-tools",
	} {
		if !warned(r, id, word) {
			t.Errorf("%s: no warning mentioning %q in %v", id, word, r.Warnings)
		}
	}
}

func TestAdapterContract(t *testing.T) {
	contract.Run(t, opencode.New(), contract.Sample(t))
}

// Parity with the current flow: the repo's own opencode.json goes in through
// the model and comes out unchanged, with the layout `aval install` links.
func TestTheRepoOpenCodeConfigRendersUnchanged(t *testing.T) {
	repo := filepath.Join("..", "..", "..", "..")
	cfg, err := agentcfg.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	r, files := render(t, cfg)
	want, err := os.ReadFile(filepath.Join(repo, "config", "opencode", "opencode.json"))
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	if err := json.NewDecoder(bytes.NewReader(want)).Decode(&a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(files["opencode.json"]), &b); err != nil {
		t.Fatal(err)
	}
	// The only addition is the generative UI server every runtime now gets.
	a.(map[string]any)["mcp"].(map[string]any)["aval-ui"] = map[string]any{"type": "local", "command": []any{"aval", "ctl", "ui-mcp"}}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("opencode.json differs from config/opencode/opencode.json:\n%s", files["opencode.json"])
	}
	contract.Run(t, opencode.New(), cfg)
	if len(r.Files) == 0 {
		t.Error("nothing rendered")
	}
}
