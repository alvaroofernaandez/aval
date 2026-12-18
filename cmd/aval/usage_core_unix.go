//go:build unix || windows

package main

import (
	"slices"

	"github.com/alvaroofernaandez/aval/internal/agent/usage"
	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// claudeProvider is the transcript source whose weekly share the status line
// persists; no other provider exposes one yet (docs/usage-limits.md).
const claudeProvider = "claude"

// codexProvider is the provider whose weekly share comes from its session
// files (usage.ReadCodexWeek).
const codexProvider = "codex"

// coreUsage is api.Options.Usage: `aval usage`'s own report (usage.Build over
// the same transcripts, settings, clock and persisted rate limits) cut to the
// 7-day window of each provider in use. It reads files on each call.
func coreUsage(c cmdIO, home string) func() ([]api.ProviderUsage, error) {
	return func() ([]api.ProviderUsage, error) {
		billing, _, err := usageSettings(home, c)
		if err != nil {
			return nil, err
		}
		rates, err := usageRateLimits("", nil, c.env)
		if err != nil {
			return nil, err
		}
		rates.Codex = usage.ReadCodexWeek(usage.CodexSessionsDir(c.env, home), usageNow())
		corpus, err := usage.Read(usage.Roots(c.env, home))
		if err != nil {
			return nil, err
		}
		return providerUsage(corpus, billing, rates), nil
	}
}

// providerUsage builds one row per source in the corpus, plus Claude Code and
// Codex when they reported a limit; no other provider has rate limits to pass on.
func providerUsage(corpus usage.Corpus, billing string, rates usage.RateLimits) []api.ProviderUsage {
	var extra []string
	if rates.SevenDay != nil {
		extra = append(extra, claudeProvider)
	}
	if rates.Codex != nil {
		extra = append(extra, codexProvider)
	}
	var out []api.ProviderUsage
	for _, p := range providerReports(corpus, billing, rates, extra) {
		row := providerRow(p.name, p.rep)
		if p.name == codexProvider && row.SharePercent != nil {
			row.LimitSource = api.LimitSessionFile
		}
		out = append(out, row)
	}
	return out
}

// providerReport is `aval usage`'s report cut to one provider's entries.
type providerReport struct {
	name string
	rep  usage.Report
}

// providerReports builds a report per source in the corpus, plus the extra
// providers that reported a limit with no transcript; sorted by name. Claude
// gets the status line's limits and Codex its weekly share.
func providerReports(corpus usage.Corpus, billing string, rates usage.RateLimits, extra []string) []providerReport {
	var providers []string
	for _, e := range corpus.Entries {
		if !slices.Contains(providers, e.Source) {
			providers = append(providers, e.Source)
		}
	}
	for _, p := range extra {
		if !slices.Contains(providers, p) {
			providers = append(providers, p)
		}
	}
	slices.Sort(providers)
	out := make([]providerReport, 0, len(providers))
	for _, p := range providers {
		var own usage.Corpus
		for _, e := range corpus.Entries {
			if e.Source == p {
				own.Entries = append(own.Entries, e)
			}
		}
		var rl usage.RateLimits
		switch p {
		case claudeProvider:
			rl = rates
		case codexProvider:
			rl.SevenDay = rates.Codex
		}
		out = append(out, providerReport{p, usage.Build(own, usage.Options{By: usage.ByDay, Now: usageNow(), Loc: usageLoc, Billing: billing, Rates: rl})})
	}
	return out
}

// providerRow is a provider's row from its report. Spend follows `aval usage
// --json`: dollars only under billing api and only when something is priced.
func providerRow(provider string, rep usage.Report) api.ProviderUsage {
	w := rep.Week7d
	row := api.ProviderUsage{Provider: provider, Tokens: w.Tokens.Total(), Window: "7d", SharePercent: w.Share, LimitSource: api.LimitNone}
	if w.Share != nil {
		row.LimitSource = api.LimitStatusLine
	}
	if rep.Billing == usage.BillingAPI && !(w.Messages > 0 && w.Unpriced == w.Messages) {
		usd := w.Cost.Dollars()
		row.SpendUSD = &usd
	}
	return row
}
