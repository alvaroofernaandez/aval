//go:build unix

package api_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

func TestUsageWindowReturnsEachProvidersBlockWithNAWhereNothingIsExposed(t *testing.T) {
	spend, share, rem := 0.5, 42.0, int64(7200)
	want := []api.WindowUsage{
		{Provider: "claude", Active: true, Start: "2026-11-21T10:00:00Z", End: "2026-11-21T15:00:00Z", RemainingS: &rem, SpendUSD: &spend, Tokens: 90, SharePercent: &share, LimitSource: api.LimitStatusLine},
		{Provider: "pi", LimitSource: api.LimitNone},
	}
	c := dial(t, start(t, api.Options{UsageWindow: func() ([]api.WindowUsage, error) { return want, nil }}))
	var raw json.RawMessage
	if err := c.Call("usage.window", nil, &raw); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 2 {
		t.Fatalf("usage.window = %s (%v), want two providers", raw, err)
	}
	for _, k := range []string{"spend_usd", "share_percent"} {
		if v, ok := rows[1][k]; !ok || v != nil {
			t.Errorf("pi %s = %v (present %v), want an explicit null", k, v, ok)
		}
	}
	for _, k := range []string{"start", "end", "remaining_s"} {
		if _, ok := rows[1][k]; ok {
			t.Errorf("pi has %s without an open block", k)
		}
	}
	var got []api.WindowUsage
	if err := json.Unmarshal(raw, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("usage.window:\n got %+v\nwant %+v", got, want)
	}
}

func TestUsageWindowWithoutASourceIsAnEmptyListAndASourceErrorIsInternal(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	var raw json.RawMessage
	if err := c.Call("usage.window", nil, &raw); err != nil || string(raw) != "[]" {
		t.Errorf("usage.window = %s (%v), want []", raw, err)
	}
	c = dial(t, start(t, api.Options{UsageWindow: func() ([]api.WindowUsage, error) { return nil, errors.New("boom") }}))
	if err := c.Call("usage.window", nil, &raw); !errors.Is(err, api.ErrInternal) {
		t.Errorf("source error = %v, want internal", err)
	}
}

func TestUsageWeekPassesTheSourceThroughWithExplicitNulls(t *testing.T) {
	spend, share := 0.25, 17.0
	want := api.WeekUsage{
		Billing: "api",
		Days:    []api.DayUsage{{Date: "2026-11-21", Tokens: 90, SpendUSD: &spend}},
		Agents:  []api.AgentUsage{{Agent: "claude", Model: "claude-opus-5-5", Tokens: 90, SpendUSD: &spend}},
		Limits:  []api.WeekLimit{{Provider: "claude", Percent: &share, Source: api.LimitStatusLine, Available: true}, {Provider: "pi", Source: api.LimitNone}},
	}
	c := dial(t, start(t, api.Options{UsageWeek: func() (api.WeekUsage, error) { return want, nil }}))
	var raw json.RawMessage
	if err := c.Call("usage.week", nil, &raw); err != nil {
		t.Fatal(err)
	}
	var shape struct{ Limits []map[string]any }
	if err := json.Unmarshal(raw, &shape); err != nil || len(shape.Limits) != 2 {
		t.Fatalf("usage.week = %s (%v)", raw, err)
	}
	if v, ok := shape.Limits[1]["percent"]; !ok || v != nil {
		t.Errorf("pi percent = %v (present %v), want an explicit null", v, ok)
	}
	var got api.WeekUsage
	if err := json.Unmarshal(raw, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("usage.week:\n got %+v\nwant %+v", got, want)
	}
}

func TestUsageWeekWithoutASourceIsEmptyAndASourceErrorIsInternal(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	var raw json.RawMessage
	if err := c.Call("usage.week", nil, &raw); err != nil || string(raw) != `{"billing":"","days":[],"agents":[],"limits":[]}` {
		t.Errorf("usage.week without a source = %s (%v)", raw, err)
	}
	c = dial(t, start(t, api.Options{UsageWeek: func() (api.WeekUsage, error) { return api.WeekUsage{}, errors.New("disk") }}))
	if err := c.Call("usage.week", nil, nil); !errors.Is(err, api.ErrInternal) {
		t.Errorf("a source error = %v, want internal", err)
	}
}
