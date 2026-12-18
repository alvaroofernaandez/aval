//go:build unix || windows

package main

import (
	"cmp"
	"slices"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/usage"
	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// weekDays is how many calendar days usage.week covers, today included.
const weekDays = 7

// coreUsageWeek is usage.week: the transcripts `aval usage` reads, as the
// last 7 calendar days in its time zone, by agent and model, with each
// provider's weekly limit as `aval usage --json` reports it.
func coreUsageWeek(c cmdIO, home string) func() (api.WeekUsage, error) {
	return func() (api.WeekUsage, error) {
		billing, _, err := usageSettings(home, c)
		if err != nil {
			return api.WeekUsage{}, err
		}
		rates, err := usageRateLimits("", nil, c.env)
		if err != nil {
			return api.WeekUsage{}, err
		}
		now := usageNow()
		rates.Codex = usage.ReadCodexWeek(usage.CodexSessionsDir(c.env, home), now)
		corpus, err := usage.Read(usage.Roots(c.env, home))
		if err != nil {
			return api.WeekUsage{}, err
		}
		return usageWeek(corpus, billing, rates, now.In(usageLoc)), nil
	}
}

// usageWeek builds the view at now, whose zone is the one days are cut in.
func usageWeek(corpus usage.Corpus, billing string, rates usage.RateLimits, now time.Time) api.WeekUsage {
	if billing == "" {
		billing = usage.BillingSubscription
	}
	w := api.WeekUsage{Billing: billing}
	y, m, d := now.Date()
	first := time.Date(y, m, d-(weekDays-1), 0, 0, 0, 0, now.Location())
	end := first.AddDate(0, 0, weekDays) // the whole of today, as `aval usage --by day` counts it
	var week []usage.Entry
	for _, e := range corpus.Entries {
		if !e.Time.Before(first) && e.Time.Before(end) {
			week = append(week, e)
		}
	}

	byDay := map[string]usage.Row{}
	for _, r := range usage.Aggregate(week, usage.ByDay, now.Location()) {
		byDay[r.Key] = r
	}
	for i := range weekDays {
		date := first.AddDate(0, 0, i).Format(time.DateOnly)
		r := byDay[date]
		w.Days = append(w.Days, api.DayUsage{Date: date, Tokens: r.Tokens.Total(), SpendUSD: spendOf(billing, r)})
	}

	type key struct{ agent, model string }
	byAgent := map[key][]usage.Entry{}
	for _, e := range week {
		k := key{e.Source, e.Model}
		byAgent[k] = append(byAgent[k], e)
	}
	for k, es := range byAgent {
		r := usage.Sum(usage.Aggregate(es, usage.ByDay, now.Location()))
		w.Agents = append(w.Agents, api.AgentUsage{Agent: k.agent, Model: k.model, Tokens: r.Tokens.Total(), SpendUSD: spendOf(billing, r)})
	}
	slices.SortFunc(w.Agents, func(a, b api.AgentUsage) int {
		return cmp.Or(cmp.Compare(b.Tokens, a.Tokens), cmp.Compare(a.Agent, b.Agent), cmp.Compare(a.Model, b.Model))
	})

	var extra []string
	if rates.SevenDay != nil {
		extra = append(extra, claudeProvider)
	}
	if rates.Codex != nil {
		extra = append(extra, codexProvider)
	}
	for _, p := range providerReports(corpus, billing, rates, extra) {
		l := api.WeekLimit{Provider: p.name, Percent: p.rep.Week7d.Share, Source: api.LimitNone}
		if l.Percent != nil {
			l.Available, l.Source = true, api.LimitStatusLine
			if p.name == codexProvider {
				l.Source = api.LimitSessionFile
			}
		}
		w.Limits = append(w.Limits, l)
	}
	return w
}

// spendOf is a row's dollars as `aval usage --json` gives them: only under
// billing api and only when something in it is priced.
func spendOf(billing string, r usage.Row) *float64 {
	if billing != usage.BillingAPI || r.Messages > 0 && r.Unpriced == r.Messages {
		return nil
	}
	usd := r.Cost.Dollars()
	return &usd
}
