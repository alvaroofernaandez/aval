//go:build unix

package api_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

func TestUsageReturnsEachProviderWithNAWhereNothingIsExposed(t *testing.T) {
	spend, share := 1.25, 42.0
	want := []api.ProviderUsage{
		{Provider: "claude", SpendUSD: &spend, Tokens: 100, Window: "7d", SharePercent: &share, LimitSource: api.LimitStatusLine},
		{Provider: "pi", Tokens: 7, Window: "7d", LimitSource: api.LimitNone},
	}
	sock := start(t, api.Options{Usage: func() ([]api.ProviderUsage, error) { return want, nil }})
	c := dial(t, sock)
	var raw json.RawMessage
	if err := c.Call("usage", nil, &raw); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 2 {
		t.Fatalf("usage = %s (%v), want two providers", raw, err)
	}
	for _, k := range []string{"spend_usd", "share_percent"} {
		if v, ok := rows[1][k]; !ok || v != nil {
			t.Errorf("pi %s = %v (present %v), want an explicit null, never a number", k, v, ok)
		}
	}
	var got []api.ProviderUsage
	if err := json.Unmarshal(raw, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("usage:\n got %+v\nwant %+v", got, want)
	}
}

func TestUsageWithoutASourceIsAnEmptyList(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	var raw json.RawMessage
	if err := c.Call("usage", nil, &raw); err != nil || string(raw) != "[]" {
		t.Errorf("usage = %s (%v), want []", raw, err)
	}
}
