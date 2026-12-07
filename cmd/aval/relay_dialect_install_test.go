package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readHome(t *testing.T, home, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(home, rel))
	if err != nil {
		return ""
	}
	return string(b)
}

func mkdirHome(t *testing.T, home string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// Opt-in made real: enabling the relay writes a runtime's hook config, but only
// for a runtime that is installed.
func TestSync_HookConfig_EnableWritesOnlyForInstalledRuntimes(t *testing.T) {
	home := relayHome(t, "", true)
	mkdirHome(t, home, ".codex", ".kimi")
	if err := relayCmd(home, nil, "enable"); err != nil {
		t.Fatal(err)
	}
	if got := readHome(t, home, ".codex/hooks.json"); !strings.Contains(got, "hook relay codex SessionStart") {
		t.Errorf("codex hooks after enable:\n%s", got)
	}
	if got := readHome(t, home, ".kimi/config.toml"); !strings.Contains(got, "hook relay kimi PreCompact") {
		t.Errorf("kimi config after enable:\n%s", got)
	}
	for _, absent := range []string{".cursor", ".gemini", ".qwen", ".copilot"} {
		if _, err := os.Stat(filepath.Join(home, absent)); err == nil {
			t.Errorf("enable created %s for a runtime that is not installed", absent)
		}
	}
}

func TestSync_HookConfig_DisableRemovesOursAndKeepsTheRest(t *testing.T) {
	home := relayHome(t, "", true)
	mkdirHome(t, home, ".gemini", ".copilot")
	mine := `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"echo mine"}]}]}}`
	if err := os.WriteFile(filepath.Join(home, ".gemini", "settings.json"), []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := relayCmd(home, nil, "enable"); err != nil {
		t.Fatal(err)
	}
	if err := relayCmd(home, nil, "disable"); err != nil {
		t.Fatal(err)
	}
	got := readHome(t, home, ".gemini/settings.json")
	if strings.Contains(got, "hook relay") || !strings.Contains(got, "echo mine") {
		t.Errorf("gemini settings after disable:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(home, ".copilot", "hooks", "aval-relay.json")); err == nil {
		t.Error("disable left the copilot file aval created")
	}
}

func TestSync_HookConfig_EnableTwiceChangesNothing(t *testing.T) {
	home := relayHome(t, "", true)
	mkdirHome(t, home, ".cursor")
	if err := relayCmd(home, nil, "enable"); err != nil {
		t.Fatal(err)
	}
	first := readHome(t, home, ".cursor/hooks.json")
	if err := relayCmd(home, nil, "enable"); err != nil {
		t.Fatal(err)
	}
	if second := readHome(t, home, ".cursor/hooks.json"); first == "" || second != first {
		t.Errorf("second enable changed the file:\n%s\n--\n%s", first, second)
	}
}
