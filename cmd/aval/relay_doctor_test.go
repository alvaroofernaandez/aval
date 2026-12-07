package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

type relayDoctorJSON struct {
	Tier     string `json:"tier"`
	Findings []struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	} `json:"findings"`
	Limits []struct {
		Code    string `json:"code"`
		Runtime string `json:"runtime"`
	} `json:"limits"`
}

// relayDoctorHome writes settings under a fresh home and, when mod is set, the mod
// directory; it returns the home.
func relayDoctorHome(t *testing.T, settings string, mod bool) string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if mod {
		if err := os.MkdirAll(filepath.Join(home, ".claude", "aval-relay"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

func runRelayDoctor(t *testing.T, home string) (invocation, relayDoctorJSON) {
	t.Helper()
	env := map[string]string{"HOME": home, "USERPROFILE": home, "XDG_STATE_HOME": filepath.Join(home, "state"), "AVAL_NO_UPDATE_CHECK": "1"}
	r := runIn(t, env, "", "relay", "doctor", "--json")
	var d relayDoctorJSON
	if err := json.Unmarshal([]byte(r.stdout), &d); err != nil {
		t.Fatalf("stdout is not JSON: %q (%v), stderr %q", r.stdout, err, r.stderr)
	}
	return r, d
}

func relayHealthySettings(t *testing.T, home string) string {
	mod := filepath.Join(home, ".claude", "aval-relay")
	window := relayPolicy(func(string) string { return "" }).HardTokens + compactionBuffer
	b, _ := json.Marshal(map[string]any{"env": map[string]any{
		envRelay: "1", envWindow: jsonInt(window), envPluginDirs: mod,
	}})
	return string(b)
}

func jsonInt(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestRelayDoctor_FlagsModNotLoaded(t *testing.T) {
	home := relayDoctorHome(t, `{"env":{"AVAL_RELAY":"1"}}`, false)
	r, d := runRelayDoctor(t, home)
	if r.code != 1 {
		t.Fatalf("exit %d, want 1 for a finding", r.code)
	}
	found := false
	for _, f := range d.Findings {
		found = found || f.Code == relay.FindModNotLoaded
	}
	if !found {
		t.Fatalf("findings %+v, want %s", d.Findings, relay.FindModNotLoaded)
	}
}

func TestRelayDoctor_HealthyExitsZeroAndPrintsTier(t *testing.T) {
	home := relayDoctorHome(t, "{}", true)
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(relayHealthySettings(t, home)), 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := runRelayDoctor(t, home)
	if r.code != 0 || len(d.Findings) != 0 || d.Tier != "T0" {
		t.Fatalf("exit %d, doctor %+v, want exit 0, no findings, tier T0", r.code, d)
	}
}

func TestRelayDoctor_FlagsSlowSessionStartHooks(t *testing.T) {
	home := relayDoctorHome(t, "{}", true)
	b, _ := json.Marshal(map[string]any{
		"env": map[string]any{
			envRelay:      "1",
			envWindow:     jsonInt(relayPolicy(func(string) string { return "" }).HardTokens + compactionBuffer),
			envPluginDirs: filepath.Join(home, ".claude", "aval-relay"),
		},
		"hooks": map[string]any{"SessionStart": []any{map[string]any{"hooks": []any{
			map[string]any{"type": "command", "command": "slowtool start", "timeout": 30},
			map[string]any{"type": "command", "command": "aval hook x", "timeout": 30},
			map[string]any{"type": "command", "command": "quick", "timeout": 2},
		}}}},
	})
	s := string(b)
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	r, d := runRelayDoctor(t, home)
	if r.code != 1 || len(d.Findings) != 1 || d.Findings[0].Code != relay.FindSlowSessionHook || d.Findings[0].Detail != "slowtool start" {
		t.Fatalf("exit %d, findings %+v, want one slow hook: slowtool start", r.code, d.Findings)
	}
}
