package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	if !got["codex"] || !got["gemini"] || got["cursor"] || r.code != 0 {
		t.Errorf("limits %+v, exit %d; want codex and gemini only, exit 0", d.Limits, r.code)
	}
}
