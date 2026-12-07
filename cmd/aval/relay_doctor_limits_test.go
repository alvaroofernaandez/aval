package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The honest limit: these runtimes give aval no way to compact before their
// own threshold, so the doctor says so for each one whose hooks are installed.
// It is information, not a problem: the exit code stays 0.
func TestDoctor_NoEarlyTrigger(t *testing.T) {
	home := relayDoctorHome(t, "{}", true)
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(relayHealthySettings(t, home)), 0o600); err != nil {
		t.Fatal(err)
	}
	mkdirHome(t, home, ".codex", ".gemini")
	if err := relayCmd(home, nil, "enable"); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"HOME": home, "USERPROFILE": home, "XDG_STATE_HOME": filepath.Join(home, "state"), "AVAL_NO_UPDATE_CHECK": "1"}
	r := runIn(t, env, "", "relay", "doctor", "--json")
	var d struct {
		Limits []struct{ Code, Runtime string } `json:"limits"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &d); err != nil {
		t.Fatalf("stdout %q: %v", r.stdout, err)
	}
	got := map[string]bool{}
	for _, l := range d.Limits {
		if l.Code == "no-early-trigger" {
			got[l.Runtime] = true
		}
	}
	if got["codex"] || !got["gemini"] || got["cursor"] || r.code != 0 {
		t.Errorf("limits %+v, exit %d; want gemini only (codex has an early trigger), exit 0", d.Limits, r.code)
	}
}

// A compaction limit the user set is theirs: aval leaves it, and the doctor
// says so as an informational line (a limit, exit 0), not as a problem.
func TestDoctor_EarlyTriggerUserValueIsInformation(t *testing.T) {
	home := relayDoctorHome(t, "{}", true)
	mkdirHome(t, home, ".codex")
	if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("model_auto_compact_token_limit = 99000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := relayCmd(home, nil, "enable"); err != nil {
		t.Fatal(err)
	}
	r, d := runRelayDoctor(t, home)
	found := false
	for _, l := range d.Limits {
		found = found || (l.Code == "early-trigger-user" && l.Runtime == "codex")
	}
	if !found || len(d.Findings) != 0 || r.code != 0 {
		t.Errorf("limits %+v, findings %+v, exit %d; want an early-trigger-user limit for codex, no findings, exit 0", d.Limits, d.Findings, r.code)
	}
	text := runIn(t, map[string]string{"HOME": home, "USERPROFILE": home, "XDG_STATE_HOME": filepath.Join(home, "state"), "AVAL_NO_UPDATE_CHECK": "1", "AVAL_LANG": "en"}, "", "relay", "doctor")
	if !strings.Contains(text.stdout, "model_auto_compact_token_limit") || text.code != 0 {
		t.Errorf("text output %q, exit %d; want a line naming the user's limit, exit 0", text.stdout, text.code)
	}
}

// With the relay off the user's key is not reported.
func TestDoctor_EarlyTriggerNoConflictWhileRelayIsOff(t *testing.T) {
	home := relayDoctorHome(t, "{}", true)
	mkdirHome(t, home, ".codex")
	if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte("model_auto_compact_token_limit = 99000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, d := runRelayDoctor(t, home); len(d.Findings) != 0 || len(d.Limits) != 0 {
		t.Errorf("findings %+v, limits %+v with the relay off, want none", d.Findings, d.Limits)
	}
}
