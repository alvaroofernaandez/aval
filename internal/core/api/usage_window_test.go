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
