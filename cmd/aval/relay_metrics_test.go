package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

// steppedClock returns a clock that moves by step on every reading.
func steppedClock(step time.Duration) func() time.Time {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	return func() time.Time {
		now = now.Add(step)
		return now
	}
}

func TestMetrics_RecordsTheCostsOfARelay(t *testing.T) {
	prev := relayClock
	relayClock = steppedClock(40 * time.Millisecond)
	t.Cleanup(func() { relayClock = prev })

	state := t.TempDir()
	compact(t, state, relayFixture(t), nil)
	r := runIn(t, map[string]string{"XDG_STATE_HOME": state}, `{"version":1,"session_id":"session-a","tokens":20000}`, "relay", "commit")
	if r.code != 0 {
		t.Fatalf("commit exit %d", r.code)
	}
	ms, err := (statefs.Store{Dir: filepath.Join(state, "aval", "relay")}).ReadMetrics()
	if err != nil || len(ms) != 1 {
		t.Fatalf("metrics %+v, %v; want one relay", ms, err)
	}
	m := ms[0]
	if m.RelayMs != 40 {
		t.Errorf("relay_ms = %d, want 40: hook enter to return, on the injected clock", m.RelayMs)
	}
	if m.InstallMs <= 0 {
		t.Errorf("install_ms = %d, want the time from the answer to the first measure", m.InstallMs)
	}
	if m.Tier != "T0" {
		t.Errorf("tier = %q, want T0 for a replace", m.Tier)
	}
	if want := (63_795 - 20_000) * 100 / 63_795; m.FreedPct != want {
		t.Errorf("freed_pct = %d, want %d", m.FreedPct, want)
	}
	if m.CapsuleTokens <= 0 || m.TailTokens <= 0 {
		t.Errorf("capsule %d tail %d tokens, want both measured", m.CapsuleTokens, m.TailTokens)
	}
}

func TestMetrics_AppendsFirstRequestCacheTokens(t *testing.T) {
	state := t.TempDir()
	compact(t, state, relayFixture(t), nil)
	in := `{"version":1,"session_id":"session-a","tokens":20000,"cache_read_input_tokens":14576,"cache_creation_input_tokens":28051}`
	runIn(t, map[string]string{"XDG_STATE_HOME": state}, in, "relay", "commit")
	ms, _ := (statefs.Store{Dir: filepath.Join(state, "aval", "relay")}).ReadMetrics()
	if len(ms) != 1 || ms[0].CacheRead != 14576 || ms[0].CacheCreation != 28051 {
		t.Fatalf("metrics %+v, want the first request's cache tokens", ms)
	}
}

func TestRelayLog_ShowsTheMeasuredCosts(t *testing.T) {
	state := t.TempDir()
	store := statefs.Store{Dir: filepath.Join(state, "aval", "relay")}
	at := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	for i := range 3 {
		if err := store.AppendMetric(statefs.Metric{
			At: at.Add(time.Duration(i) * 30 * time.Minute), Session: "s", Trigger: "auto-compact", Action: "replace",
			Before: 100_000, After: 40_000, RelayMs: 12, InstallMs: 900, Tier: "T0", FreedPct: 60,
			CapsuleTokens: 1500, TailTokens: 8000, CacheRead: 14576, CacheCreation: 28051,
		}); err != nil {
			t.Fatal(err)
		}
	}
	env := map[string]string{"XDG_STATE_HOME": state, "AVAL_NO_UPDATE_CHECK": "1"}
	out := runIn(t, env, "", "relay", "log", "--lang", "en").stdout
	for _, want := range []string{"T0", "12 ms", "900 ms", "60%", "capsule 2k", "tail 8k", "cache read 15k", "cache write 28k", "3 relays", "epochs/h"} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %q:\n%s", want, out)
		}
	}
	if es := runIn(t, env, "", "relay", "log", "--lang", "es").stdout; !strings.Contains(es, "3 relays") || !strings.Contains(es, "épocas/h") {
		t.Errorf("spanish log lacks its aggregate:\n%s", es)
	}
}

func TestMetrics_BrakeActivationsNameTheirReason(t *testing.T) {
	state := t.TempDir()
	store := statefs.Store{Dir: filepath.Join(state, "aval", "relay")}
	// The second relay carries the same fingerprint: the no-progress brake.
	compact(t, state, relayFixture(t), nil)
	if err := store.Commit("session-a", 20_000); err != nil {
		t.Fatal(err)
	}
	compact(t, state, relayFixture(t), nil)
	var braked []statefs.Metric
	ms, _ := store.ReadMetrics()
	for _, m := range ms {
		if m.Brake != "" {
			braked = append(braked, m)
		}
	}
	if len(braked) != 1 || braked[0].Brake != "no_progress" {
		t.Fatalf("metrics %+v, want one line with brake no_progress", ms)
	}
}
