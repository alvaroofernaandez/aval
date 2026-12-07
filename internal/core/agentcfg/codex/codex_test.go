package codex_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
	"github.com/alvaroofernaandez/aval/internal/core/agentcfg/codex"
	"github.com/alvaroofernaandez/aval/internal/core/agentcfg/contract"
)

func render(t *testing.T, cfg agentcfg.Config) (agentcfg.Rendered, map[string]string) {
	t.Helper()
	r, err := codex.New().Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range r.Files {
		files[f.Path] = string(f.Data)
	}
	return r, files
}

func TestRenderLaysOutACodexHome(t *testing.T) {
	_, files := render(t, contract.Sample(t))
	var paths []string
	for p := range files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	want := []string{"AGENTS.md", "agents/planner.toml", "config.toml", "hooks.json",
		"skills/aval-tdd/SKILL.md", "skills/aval-tdd/references/level.md", "skills/debug/SKILL.md", "skills/ship/SKILL.md"}
	if !slices.Equal(paths, want) {
		t.Fatalf("files = %v\nwant    %v", paths, want)
	}
	if files["AGENTS.md"] != "## Rules\n\nStrict TDD.\n" {
		t.Errorf("AGENTS.md = %q", files["AGENTS.md"])
	}
	if files["skills/aval-tdd/references/level.md"] != "levels\n" {
		t.Error("a skill file was not copied byte for byte")
	}
}

// config.toml is what `codex mcp add` writes: [mcp_servers.<name>] with
// command and args, or url; a denied server is left out.
func TestConfigTomlHoldsTheMCPServers(t *testing.T) {
	_, files := render(t, contract.Sample(t))
	want := "[mcp_servers.docs]\ncommand = \"docs-mcp\"\nargs = [\"--stdio\"]\n\n[mcp_servers.remote]\nurl = \"https://x.example/mcp\"\n"
	if files["config.toml"] != want {
		t.Errorf("config.toml = %q\nwant         %q", files["config.toml"], want)
	}
}

func TestHooksJSONKeepsTheEventsCodexHas(t *testing.T) {
	r, files := render(t, contract.Sample(t))
	want := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"aval hook guard","timeout":5}]}]}}`
	var got, exp any
	if err := json.Unmarshal([]byte(files["hooks.json"]), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &exp); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, exp) {
		t.Errorf("hooks.json = %s\nwant        %s", files["hooks.json"], want)
	}
	if !slices.Contains(r.Projected, "hook.PreToolUse.0") || slices.Contains(r.Projected, "hook.Notification.0") {
		t.Errorf("projected = %v", r.Projected)
	}
}

func TestAgentBecomesARoleFile(t *testing.T) {
	_, files := render(t, contract.Sample(t))
	want := "name = \"planner\"\ndescription = \"Plans\"\ndeveloper_instructions = \"\"\"\nYou plan.\n\"\"\"\n"
	if files["agents/planner.toml"] != want {
		t.Errorf("planner.toml = %q\nwant          %q", files["agents/planner.toml"], want)
	}
}

// Codex removed custom prompts: a command is delivered as a skill.
func TestCommandBecomesASkill(t *testing.T) {
	_, files := render(t, contract.Sample(t))
	want := "---\nname: debug\ndescription: Debug a log\n---\nDebug `$ARGUMENTS`.\n"
	if files["skills/debug/SKILL.md"] != want {
		t.Errorf("debug skill = %q\nwant        %q", files["skills/debug/SKILL.md"], want)
	}
}

func TestACommandThatClashesWithASkillIsLeftOut(t *testing.T) {
	cfg := contract.Sample(t)
	cfg.Commands[0].Name = "aval-tdd"
	r, files := render(t, cfg)
	if !strings.Contains(files["skills/aval-tdd/SKILL.md"], "Body.") {
		t.Error("the skill was overwritten by the command")
	}
	if slices.Contains(r.Projected, "command.aval-tdd") || !warned(r, "command.aval-tdd", "skill") {
		t.Errorf("clash: projected=%v warnings=%v", r.Projected, r.Warnings)
	}
}

func warned(r agentcfg.Rendered, id, word string) bool {
	for _, w := range r.Warnings {
		if w.ID == id && strings.Contains(w.Reason, word) {
			return true
		}
	}
	return false
}

// What Codex cannot express is reported, per element, with the reason.
func TestLossesAreReported(t *testing.T) {
	r, _ := render(t, contract.Sample(t))
	for id, word := range map[string]string{
		"permission.deny.Read(~/.ssh/**)": "permission",
		"hook.Notification.0":             "Notification",
		"agent.planner":                   "model",
		"command.ship":                    "allowed-tools",
	} {
		if !warned(r, id, word) {
			t.Errorf("%s: no warning mentioning %q in %v", id, word, r.Warnings)
		}
	}
}

func TestAdapterContract(t *testing.T) {
	contract.Run(t, codex.New(), contract.Sample(t))
}

func TestAdapterContractOnTheRepo(t *testing.T) {
	cfg, err := agentcfg.Load(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	contract.Run(t, codex.New(), cfg)
}

// The real CLI reads what is rendered: `codex mcp list --json` on a throwaway
// CODEX_HOME names both servers. Skipped when codex is not installed.
func TestRealCodexReadsTheMCPServers(t *testing.T) {
	bin, err := exec.LookPath("codex")
	if err != nil {
		t.Skip("codex is not installed")
	}
	_, files := render(t, contract.Sample(t))
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(files["config.toml"]), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "mcp", "list", "--json")
	cmd.Env = append(os.Environ(), "CODEX_HOME="+home, "HOME="+home)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("codex mcp list: %v", err)
	}
	var servers []struct{ Name string }
	if err := json.Unmarshal(out, &servers); err != nil {
		t.Fatalf("codex mcp list --json = %s: %v", out, err)
	}
	var names []string
	for _, s := range servers {
		names = append(names, s.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"docs", "remote"}) {
		t.Errorf("codex lists %v, want docs and remote", names)
	}
}
