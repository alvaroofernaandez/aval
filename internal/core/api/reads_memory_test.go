//go:build unix

package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// memorySource records the params it is called with and answers hits.
type memorySource struct {
	got  []api.MemorySearchParams
	hits []api.MemoryHit
	err  error
}

func (m *memorySource) search(_ context.Context, p api.MemorySearchParams) ([]api.MemoryHit, error) {
	m.got = append(m.got, p)
	return m.hits, m.err
}

func TestMemorySearchReturnsTheHitsInTheStoresOrderWithTheStableShape(t *testing.T) {
	src := &memorySource{hits: []api.MemoryHit{
		{ID: "2", Project: "aval", Type: "decision", Scope: "project", Title: "new", Content: "body", TopicKey: "k", CreatedAt: "2026-12-02T09:00:00Z"},
		{ID: "1", Project: "aval", Type: "manual", Scope: "project", Title: "old", Content: "body"},
	}}
	c := dial(t, start(t, api.Options{Memory: src.search}))
	var raw json.RawMessage
	if err := c.Call("memory.search", api.MemorySearchParams{Query: "body", Project: "aval", Type: "decision"}, &raw); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) != 2 {
		t.Fatalf("memory.search = %s (%v), want two rows", raw, err)
	}
	keys := func(m map[string]any) (ks []string) {
		for k := range m {
			ks = append(ks, k)
		}
		return
	}
	if len(rows[0]) != 8 || len(rows[1]) != 6 { // topic_key and created_at only when the store has them
		t.Errorf("keys = %v and %v, want id project type scope title content (+ topic_key, created_at)", keys(rows[0]), keys(rows[1]))
	}
	if rows[0]["id"] != "2" || rows[0]["created_at"] != "2026-12-02T09:00:00Z" || rows[1]["id"] != "1" {
		t.Errorf("rows = %v, want the source's order and created_at", rows)
	}
	want := api.MemorySearchParams{Query: "body", Project: "aval", Type: "decision", Limit: api.MemoryLimitDefault}
	if !reflect.DeepEqual(src.got, []api.MemorySearchParams{want}) {
		t.Errorf("source got %+v, want %+v", src.got, want)
	}
}

func TestMemorySearchLimitDefaultsAndIsCapped(t *testing.T) {
	for _, tc := range []struct{ asked, want int }{{0, 20}, {5, 5}, {100, 100}, {101, 100}, {5000, 100}} {
		src := &memorySource{}
		c := dial(t, start(t, api.Options{Memory: src.search}))
		if err := c.Call("memory.search", api.MemorySearchParams{Query: "x", Limit: tc.asked}, nil); err != nil {
			t.Fatal(err)
		}
		if len(src.got) != 1 || src.got[0].Limit != tc.want {
			t.Errorf("limit %d reached the source as %+v, want %d", tc.asked, src.got, tc.want)
		}
	}
}

func TestMemorySearchRefusesABlankQueryOrNegativeLimitWithoutAskingTheStore(t *testing.T) {
	src := &memorySource{}
	c := dial(t, start(t, api.Options{Memory: src.search}))
	for _, p := range []api.MemorySearchParams{{Query: ""}, {Query: " \t"}, {Query: "x", Limit: -1}} {
		if err := c.Call("memory.search", p, nil); !errors.Is(err, api.ErrBadRequest) {
			t.Errorf("memory.search %+v = %v, want bad_request", p, err)
		}
	}
	if len(src.got) != 0 {
		t.Errorf("the store was asked %+v", src.got)
	}
}

func TestMemorySearchMapsTheSourceErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want *api.Error
	}{
		"the caller's":      {fmt.Errorf("%w: %w", api.ErrBadRequest, errors.New("empty")), api.ErrBadRequest},
		"a backend failure": {errors.New("disk is gone"), api.ErrInternal},
	} {
		c := dial(t, start(t, api.Options{Memory: (&memorySource{err: tc.err}).search}))
		if err := c.Call("memory.search", api.MemorySearchParams{Query: "x"}, nil); !errors.Is(err, tc.want) {
			t.Errorf("%s: memory.search = %v, want %s", name, err, tc.want.Code)
		}
	}
}

func TestMemoryStatusTellsWhetherAStoreIsWired(t *testing.T) {
	none := func(context.Context, api.MemorySearchParams) ([]api.MemoryHit, error) { return nil, nil }
	for _, tc := range []struct {
		name string
		o    api.Options
		want string
	}{
		{"no store", api.Options{}, `{"backend":false}`},
		{"a store", api.Options{Memory: none, MemoryStore: "engram"}, `{"backend":true,"store":"engram"}`},
	} {
		c := dial(t, start(t, tc.o))
		var raw json.RawMessage
		if err := c.Call("memory.status", nil, &raw); err != nil || string(raw) != tc.want {
			t.Errorf("%s: memory.status = %s (%v), want %s", tc.name, raw, err, tc.want)
		}
	}
}

func TestMemorySearchWithoutASourceIsAnEmptyList(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	var raw json.RawMessage
	if err := c.Call("memory.search", api.MemorySearchParams{Query: "x"}, &raw); err != nil || string(raw) != "[]" {
		t.Errorf("memory.search = %s (%v), want []", raw, err)
	}
}

// A line may not pass MaxLine: the hits that would overflow it are left out.
func TestMemorySearchResultStaysUnderMaxLine(t *testing.T) {
	big := strings.Repeat("x", 400<<10)
	src := &memorySource{hits: []api.MemoryHit{
		{ID: "3", Title: "a", Content: big}, {ID: "2", Title: "b", Content: big}, {ID: "1", Title: "c", Content: big},
	}}
	c := dial(t, start(t, api.Options{Memory: src.search}))
	var raw json.RawMessage
	if err := c.Call("memory.search", api.MemorySearchParams{Query: "x"}, &raw); err != nil {
		t.Fatal(err)
	}
	var rows []api.MemoryHit
	if err := json.Unmarshal(raw, &rows); err != nil || len(rows) == 0 || len(rows) == 3 || len(raw) >= api.MaxLine {
		t.Errorf("got %d rows in %d bytes (%v), want the newest ones that fit under %d", len(rows), len(raw), err, api.MaxLine)
	}
	if len(rows) > 0 && rows[0].ID != "3" {
		t.Errorf("first row = %s, want the newest (3)", rows[0].ID)
	}
}
