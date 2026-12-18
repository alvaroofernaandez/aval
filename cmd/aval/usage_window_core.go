//go:build unix || windows

package main

import (
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/usage"
	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// coreUsageWindow is api.Options.UsageWindow: the open 5-hour block of each
// provider, from the same transcripts, settings, clock and persisted rate
// limits as `aval usage`. Blocks are built per provider; only Claude Code has
// a 5-hour share to report (the status line's), every other provider gets n/a.
// It reads files on each call.
func coreUsageWindow(c cmdIO, home string) func() ([]api.WindowUsage, error) {
	return func() ([]api.WindowUsage, error) {
		billing, _, err := usageSettings(home, c)
		if err != nil {
			return nil, err
		}
		rates, err := usageRateLimits("", nil, c.env)
		if err != nil {
			return nil, err
		}
		corpus, err := usage.Read(usage.Roots(c.env, home))
		if err != nil {
			return nil, err
		}
		var extra []string
		if rates.FiveHour != nil {
			extra = append(extra, claudeProvider)
		}
		var out []api.WindowUsage
		for _, p := range providerReports(corpus, billing, rates, extra) {
			out = append(out, windowRow(p.name, p.rep))
		}
		return out, nil
	}
}

// windowRow is a provider's row from its report. Spend follows `aval usage
// --json`: dollars only under billing api and only when something is priced.
func windowRow(provider string, rep usage.Report) api.WindowUsage {
	b := rep.Block5h
	row := api.WindowUsage{Provider: provider, Active: b.Active, Tokens: b.Tokens.Total(), SharePercent: b.Share, LimitSource: api.LimitNone}
	if b.Share != nil {
		row.LimitSource = api.LimitStatusLine
	}
	if b.Active {
		row.Start, row.End = b.Start.UTC().Format(time.RFC3339), b.End.UTC().Format(time.RFC3339)
		rem := int64(b.Remaining.Seconds())
		row.RemainingS = &rem
	}
	if rep.Billing == usage.BillingAPI && !(b.Messages > 0 && b.Unpriced == b.Messages) {
		usd := b.Cost.Dollars()
		row.SpendUSD = &usd
	}
	return row
}
