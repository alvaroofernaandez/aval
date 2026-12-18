//go:build unix

package main

import (
	"path/filepath"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

func coreUsageWeekFor(t *testing.T, vars map[string]string) api.WeekUsage {
	t.Helper()
	home, err := userHomeDir(envMap(vars))
	if err != nil {
		t.Fatal(err)
	}
	w, err := coreUsageWeek(cmdIO{env: envMap(vars), stderr: discard{}}, home)()
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestCoreUsageWeekDaysAgreeWithUsageByDay(t *testing.T) {
	fixedClock(t)
	vars := limitsEnv(t, "usage.billing = api\n")
	vars["PI_CODING_AGENT_DIR"] = filepath.Join(usageFixture, "pi")
	cli, _ := runUsageJSON(t, vars, "--by", "day")
	byDate := map[string]int64{}
	for _, r := range cli.Rows {
		byDate[r.Key] = r.Total
	}

	got := coreUsageWeekFor(t, vars)
	if got.Billing != "api" || len(got.Days) != 7 || got.Days[0].Date != "2026-11-15" || got.Days[6].Date != "2026-11-21" {
		t.Fatalf("usage.week = billing %q, days %+v; want api and 2026-11-15..21", got.Billing, got.Days)
	}
	var days, agents int64
	for _, d := range got.Days {
		if d.Tokens != byDate[d.Date] {
			t.Errorf("%s: %d tokens, aval usage --by day has %d", d.Date, d.Tokens, byDate[d.Date])
		}
		days += d.Tokens
	}
	if days == 0 {
		t.Fatal("the fixture has no tokens in the last 7 days")
	}
	seen := map[string]bool{}
	for _, a := range got.Agents {
		if a.Model == "" || a.Agent != "claude" && a.Agent != "pi" {
			t.Errorf("agent row %+v, want claude or pi with a model", a)
		}
		seen[a.Agent] = true
		agents += a.Tokens
	}
	if agents != days || !seen["claude"] || !seen["pi"] {
		t.Errorf("agents %+v sum to %d tokens, days to %d; want both agents and equal sums", got.Agents, agents, days)
	}
}

func TestCoreUsageWeekLimitsAreNAWhereNothingIsExposed(t *testing.T) {
	fixedClock(t)
	vars := limitsEnv(t, "usage.billing = subscription\n")
	vars["PI_CODING_AGENT_DIR"] = filepath.Join(usageFixture, "pi")
	vars["CODEX_HOME"] = filepath.Join(usageFixture, "codex", "weekly")

	got := coreUsageWeekFor(t, vars)
	limits := map[string]api.WeekLimit{}
	for _, l := range got.Limits {
		limits[l.Provider] = l
	}
	if l := limits["pi"]; l.Provider != "pi" || l.Available || l.Percent != nil || l.Source != api.LimitNone {
		t.Errorf("pi = %+v, want unavailable, null percent, source none", l)
	}
	if l := limits["claude"]; !l.Available || l.Percent == nil || *l.Percent != 17 || l.Source != api.LimitStatusLine {
		t.Errorf("claude = %+v, want 17 from the status line", l)
	}
	if l := limits["codex"]; !l.Available || l.Percent == nil || *l.Percent != 31.5 || l.Source != api.LimitSessionFile {
		t.Errorf("codex = %+v, want 31.5 from its session file", l)
	}
	for _, d := range got.Days {
		if d.SpendUSD != nil {
			t.Errorf("%s spend = %v under a subscription, want n/a", d.Date, *d.SpendUSD)
		}
	}
}
