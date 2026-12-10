//go:build unix

package main

import (
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// coreWindowFor is the usage.window data over env, as `aval ctl serve` wires it.
func coreWindowFor(t *testing.T, env map[string]string) map[string]api.WindowUsage {
	t.Helper()
	home, err := userHomeDir(envMap(env))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := coreUsageWindow(cmdIO{env: envMap(env), stderr: discard{}}, home)()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]api.WindowUsage{}
	for _, r := range rows {
		out[r.Provider] = r
	}
	return out
}

func TestCoreUsageWindowAgreesWithUsageWindow5hJSONInsideAnOpenBlock(t *testing.T) {
	fixedClock(t)
	env := limitsEnv(t, "usage.billing = subscription\n")
	cli, _ := runUsageJSON(t, env, "--window", "5h")
	got, ok := coreWindowFor(t, env)["claude"]
	if !ok || !got.Active || !cli.Block5h.Active {
		t.Fatalf("claude = %+v (present %v), aval usage --json block_5h active %v, want an open block", got, ok, cli.Block5h.Active)
	}
	if got.RemainingS == nil || *got.RemainingS <= 0 || *got.RemainingS != cli.Block5h.RemainingSeconds {
		t.Errorf("remaining_s = %v, aval usage --json = %d", got.RemainingS, cli.Block5h.RemainingSeconds)
	}
	start, err1 := time.Parse(time.RFC3339, got.Start)
	end, err2 := time.Parse(time.RFC3339, got.End)
	if err1 != nil || err2 != nil || end.Sub(start) != 5*time.Hour || !end.After(usageNow()) {
		t.Errorf("block = %q .. %q (%v, %v), want 5 h still open at the clock", got.Start, got.End, err1, err2)
	}
	if got.SharePercent == nil || cli.Block5h.SharePercent == nil || *got.SharePercent != *cli.Block5h.SharePercent || got.LimitSource != api.LimitStatusLine {
		t.Errorf("share = %v (%s), aval usage --json block_5h = %v", got.SharePercent, got.LimitSource, cli.Block5h.SharePercent)
	}
	if got.Tokens != cli.Total.Total || got.SpendUSD != nil {
		t.Errorf("tokens = %d spend = %v, want %d tokens and no spend under a subscription", got.Tokens, got.SpendUSD, cli.Total.Total)
	}
}

func TestCoreUsageWindowWithoutAnOpenBlockIsInactiveWithNoStart(t *testing.T) {
	fixedClock(t)
	later := usageNow().Add(30 * 24 * time.Hour)
	usageNow = func() time.Time { return later }
	env := limitsEnv(t, "usage.billing = api\n")
	got, ok := coreWindowFor(t, env)["claude"]
	if !ok || got.Active || got.Start != "" || got.End != "" || got.RemainingS != nil || got.Tokens != 0 {
		t.Errorf("claude = %+v (present %v), want an inactive window with no start, end or remaining", got, ok)
	}
}
