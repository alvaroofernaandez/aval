package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

func TestConductor_DetectsWorktreeChain(t *testing.T) {
	wt := t.TempDir()
	h := relay.DetectHost(func(k string) string {
		if k == "CONDUCTOR_WORKSPACE_PATH" {
			return wt
		}
		return ""
	})
	if h.Name != relay.HostConductor || h.Worktree != wt {
		t.Fatalf("host %+v, want conductor in %s", h, wt)
	}
	a, b := h.ChainKey("relay-1"), h.ChainKey("relay-2")
	if a != b || strings.Contains(a, "relay-") {
		t.Errorf("keys %q and %q: epochs of one worktree must share one key named by the path", a, b)
	}
	other := relay.Host{Name: relay.HostConductor, Worktree: filepath.Join(wt, "other")}
	if other.ChainKey("relay-1") == a {
		t.Error("two worktrees share a chain key")
	}
	if got := (relay.Host{}).ChainKey("relay-1"); got != "relay-1" {
		t.Errorf("no host: key %q, want the session", got)
	}
	if relay.DetectHost(func(string) string { return "" }).Name != "" {
		t.Error("an empty environment must not detect a host")
	}
}

// The brake of one workspace holds across its epochs: a second session id in
// the same worktree with the same fingerprint is refused as no progress.
func TestConductor_ChainSurvivesTheEpoch(t *testing.T) {
	state := t.TempDir()
	env := map[string]string{"CONDUCTOR_WORKSPACE_PATH": t.TempDir()}
	compact(t, state, relayFixture(t), env)
	second := strings.ReplaceAll(relayFixture(t), "session-a", "session-b")
	resp, _ := compact(t, state, second, env)
	if resp.Reason != "brake:no_progress" {
		t.Fatalf("got %+v, want the no-progress brake across epochs", resp)
	}
}

func TestConductor_DoctorSaysUnknownForWhatItCannotVerify(t *testing.T) {
	home := relayDoctorHome(t, relayHealthySettings0(t), true)
	wt := t.TempDir()
	env := map[string]string{"HOME": home, "USERPROFILE": home, "XDG_STATE_HOME": filepath.Join(home, "state"), "AVAL_NO_UPDATE_CHECK": "1", "CONDUCTOR_WORKSPACE_PATH": wt}
	var d struct {
		Host struct {
			Name     string            `json:"name"`
			Worktree string            `json:"worktree"`
			Checks   map[string]string `json:"checks"`
		} `json:"host"`
	}
	r := runIn(t, env, "", "relay", "doctor", "--json")
	if err := json.Unmarshal([]byte(r.stdout), &d); err != nil {
		t.Fatalf("stdout %q: %v", r.stdout, err)
	}
	if d.Host.Name != "conductor" || d.Host.Worktree != wt {
		t.Fatalf("host %+v, want conductor in %s", d.Host, wt)
	}
	want := map[string]string{"worktree": "ok", "user-plugins": "unknown", "hooks": "unknown", "mcp": "unknown"}
	for k, v := range want {
		if d.Host.Checks[k] != v {
			t.Errorf("check %s = %q, want %q", k, d.Host.Checks[k], v)
		}
	}
}

func relayHealthySettings0(t *testing.T) string { return `{}` }
