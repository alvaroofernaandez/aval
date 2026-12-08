//go:build unix

package main

import (
	"fmt"
	"runtime"
	"slices"

	"github.com/alvaroofernaandez/aval/internal/agent/usage"
	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// claudeProvider is the transcript source whose weekly share the status line
// persists; no other provider exposes one yet (docs/usage-limits.md).
const claudeProvider = "claude"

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
		corpus, err := usage.Read(usage.Roots(c.env, home))
		if err != nil {
			return nil, err
		}
		return providerUsage(corpus, billing, rates), nil
	}
}

// providerUsage builds one row per source in the corpus, plus Claude Code when
// it reported a limit. Only Claude Code has rate limits to pass on.
func providerUsage(corpus usage.Corpus, billing string, rates usage.RateLimits) []api.ProviderUsage {
	var providers []string
	for _, e := range corpus.Entries {
		if !slices.Contains(providers, e.Source) {
			providers = append(providers, e.Source)
		}
	}
	if rates.SevenDay != nil && !slices.Contains(providers, claudeProvider) {
		providers = append(providers, claudeProvider)
	}
	slices.Sort(providers)
	out := make([]api.ProviderUsage, 0, len(providers))
	for _, p := range providers {
		var own usage.Corpus
		for _, e := range corpus.Entries {
			if e.Source == p {
				own.Entries = append(own.Entries, e)
			}
		}
		var rl usage.RateLimits
		if p == claudeProvider {
			rl = rates
		}
		rep := usage.Build(own, usage.Options{By: usage.ByDay, Now: usageNow(), Loc: usageLoc, Billing: billing, Rates: rl})
		out = append(out, providerRow(p, rep))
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

var _ = fmt.Sprint
var _ = runtime.GOOS
