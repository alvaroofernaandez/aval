//go:build unix

package main

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

const claudeLimits = `{"rate_limits":{"five_hour":{"used_percentage":42},"seven_day":{"used_percentage":17}}}`

// coreUsageFor is the usage method's data over env, as `aval ctl serve` wires it.
func coreUsageFor(t *testing.T, env map[string]string) map[string]api.ProviderUsage {
	t.Helper()
	home, err := userHomeDir(envMap(env))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := coreUsage(cmdIO{env: envMap(env), stderr: discard{}}, home)()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]api.ProviderUsage{}
	for _, r := range rows {
		out[r.Provider] = r
	}
	return out
}

// limitsEnv is usageEnv with the status line's persisted rate limits.
func limitsEnv(t *testing.T, cfg string) map[string]string {
	t.Helper()
	env := usageEnv(t, cfg)
	env["XDG_STATE_HOME"] = filepath.Join(t.TempDir(), "state")
	storedLimits(t, env, claudeLimits, time.Minute)
	return env
}

func TestCoreUsageAgreesWithUsageJSONOnSpendAndTokens(t *testing.T) {
	fixedClock(t)
	env := limitsEnv(t, "usage.billing = api\n")
	cli, _ := runUsageJSON(t, env)
	got := coreUsageFor(t, env)["claude"]
	if got.SpendUSD == nil || cli.Week7d.CostUSD == nil || *got.SpendUSD != *cli.Week7d.CostUSD {
		t.Errorf("spend = %v, aval usage --json week_7d = %v", got.SpendUSD, cli.Week7d.CostUSD)
	}
	if got.Tokens != cli.Week7d.Total || got.Window != "7d" {
		t.Errorf("tokens/window = %d %q, want %d 7d", got.Tokens, got.Window, cli.Week7d.Total)
	}
}

func TestCoreUsageAgreesWithUsageJSONOnTheWeeklyShare(t *testing.T) {
	fixedClock(t)
	env := limitsEnv(t, "usage.billing = subscription\n")
	cli, _ := runUsageJSON(t, env)
	got := coreUsageFor(t, env)["claude"]
	if got.SharePercent == nil || cli.Week7d.SharePercent == nil || *got.SharePercent != *cli.Week7d.SharePercent || got.LimitSource != api.LimitStatusLine {
		t.Errorf("share = %v (%s), aval usage --json week_7d = %v", got.SharePercent, got.LimitSource, cli.Week7d.SharePercent)
	}
	if got.SpendUSD != nil {
		t.Errorf("spend = %v under a subscription, want n/a like the CLI", *got.SpendUSD)
	}
}

func TestCoreUsageGivesNAToAProviderWithNoExposedLimit(t *testing.T) {
	fixedClock(t)
	env := limitsEnv(t, "usage.billing = api\n")
	env["PI_CODING_AGENT_DIR"] = filepath.Join(usageFixture, "pi")

	rows := coreUsageFor(t, env)
	pi, ok := rows["pi"]
	if !ok || pi.SharePercent != nil || pi.LimitSource != api.LimitNone {
		t.Errorf("pi = %+v (present %v), want a null share and source none", pi, ok)
	}
	if rows["claude"].SharePercent == nil {
		t.Errorf("claude lost its share beside pi: %+v", rows["claude"])
	}
	cli, _ := runUsageJSON(t, env)
	var spend float64
	var tokens int64
	for _, r := range rows {
		tokens += r.Tokens
		if r.SpendUSD != nil {
			spend += *r.SpendUSD
		}
	}
	if tokens != cli.Week7d.Total || cli.Week7d.CostUSD == nil || math.Abs(spend-*cli.Week7d.CostUSD) > 1e-9 {
		t.Errorf("providers sum to %d tokens / %v USD, aval usage --json week_7d has %d / %v", tokens, spend, cli.Week7d.Total, cli.Week7d.CostUSD)
	}
}

func TestCoreUsageWithoutAReadingIsNA(t *testing.T) {
	fixedClock(t)
	env := usageEnv(t, "")
	env["XDG_STATE_HOME"] = filepath.Join(t.TempDir(), "state")
	if r := coreUsageFor(t, env)["claude"]; r.SpendUSD != nil || r.SharePercent != nil || r.LimitSource != api.LimitNone {
		t.Errorf("subscription without a reading = %+v, want n/a spend and share", r)
	}
}

func TestCoreUsageReadsTheCodexWeeklyShareAndAgreesWithUsageJSON(t *testing.T) {
	fixedClock(t)
	env := limitsEnv(t, "usage.billing = subscription\n")
	env["CODEX_HOME"] = filepath.Join(usageFixture, "codex", "weekly")

	got, ok := coreUsageFor(t, env)["codex"]
	if !ok || got.SharePercent == nil || *got.SharePercent != 31.5 || got.LimitSource != api.LimitSessionFile || got.Window != "7d" {
		t.Fatalf("codex = %+v (present %v), want share 31.5 from session_file", got, ok)
	}
	cli, _ := runUsageJSON(t, env)
	if c, ok := cli.Week7d.ProviderShares["codex"]; !ok || c != *got.SharePercent {
		t.Errorf("aval usage --json week_7d.provider_shares = %v, want codex %v", cli.Week7d.ProviderShares, *got.SharePercent)
	}
	if cli.Week7d.SharePercent == nil || *cli.Week7d.SharePercent != 17 {
		t.Errorf("week_7d.share_percent = %v, want Claude's 17 unchanged", cli.Week7d.SharePercent)
	}
	if r := coreUsageFor(t, env)["claude"]; r.SharePercent == nil || *r.SharePercent != 17 || r.LimitSource != api.LimitStatusLine {
		t.Errorf("claude lost its share beside codex: %+v", r)
	}
}

func TestCoreUsageGivesNAForACodexWithoutAWeeklyLimit(t *testing.T) {
	for _, dir := range []string{"no_secondary", "other_window", "expired", "latest_without", "missing"} {
		t.Run(dir, func(t *testing.T) {
			fixedClock(t)
			env := limitsEnv(t, "usage.billing = subscription\n")
			env["CODEX_HOME"] = filepath.Join(usageFixture, "codex", dir)
			if r, ok := coreUsageFor(t, env)["codex"]; ok && (r.SharePercent != nil || r.LimitSource != api.LimitNone) {
				t.Errorf("codex = %+v, want n/a", r)
			}
			cli, _ := runUsageJSON(t, env)
			if _, ok := cli.Week7d.ProviderShares["codex"]; ok {
				t.Errorf("aval usage --json reports a codex share: %v", cli.Week7d.ProviderShares)
			}
		})
	}
}
