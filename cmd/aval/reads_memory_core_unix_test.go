//go:build unix

package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/agent/memory"
	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// memoryCore saves three observations in the default store of a scratch state
// dir, the one `aval memory save` writes, and returns core's search over it.
func memoryCore(t *testing.T) func(context.Context, api.MemorySearchParams) ([]api.MemoryHit, error) {
	t.Helper()
	state := t.TempDir()
	env := envMap(withHomeVars(map[string]string{"HOME": t.TempDir(), "XDG_STATE_HOME": state}))
	dir, ok := avalStateDir(env)
	if !ok {
		t.Fatal("no state dir")
	}
	s, err := memory.OpenSQLite(filepath.Join(dir, "memory", "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, o := range []memory.Observation{
		{Project: "aval", Type: "decision", Title: "use sockets", Content: "unix socket for core", TopicKey: "sock"},
		{Project: "aval", Type: "manual", Title: "socket note", Content: "second socket note"},
		{Project: "other", Type: "manual", Title: "socket elsewhere", Content: "third socket note"},
	} {
		if _, err := s.Save(context.Background(), o); err != nil {
			t.Fatal(err)
		}
	}
	return coreMemory(cmdIO{env: env})
}

func TestCoreMemoryFindsWhatMemorySaveStoredNewestFirstWithCreatedAt(t *testing.T) {
	search := memoryCore(t)
	got, err := search(context.Background(), api.MemorySearchParams{Query: "socket", Limit: 20})
	if err != nil || len(got) != 3 {
		t.Fatalf("search = %+v, %v; want three hits", got, err)
	}
	if got[0].Project != "other" || got[2].TopicKey != "sock" || got[2].Scope != "project" {
		t.Errorf("hits = %+v, want newest first and every field", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].CreatedAt < got[i].CreatedAt { // one zone and one precision: RFC 3339 sorts as time
			t.Errorf("created_at %q before %q: not newest first", got[i-1].CreatedAt, got[i].CreatedAt)
		}
	}
	if got[0].CreatedAt == "" {
		t.Error("created_at is empty")
	}
}

func TestCoreMemoryHonoursTypeProjectAndLimit(t *testing.T) {
	search := memoryCore(t)
	for name, tc := range map[string]struct {
		p    api.MemorySearchParams
		want int
	}{
		"type":    {api.MemorySearchParams{Query: "socket", Type: "decision", Limit: 20}, 1},
		"project": {api.MemorySearchParams{Query: "socket", Project: "aval", Limit: 20}, 2},
		"limit":   {api.MemorySearchParams{Query: "socket", Limit: 1}, 1},
	} {
		if got, err := search(context.Background(), tc.p); err != nil || len(got) != tc.want {
			t.Errorf("%s: %d hits (%v), want %d", name, len(got), err, tc.want)
		}
	}
}

func TestCoreMemoryBlankQueryIsABadRequestThatKeepsErrEmpty(t *testing.T) {
	_, err := memoryCore(t)(context.Background(), api.MemorySearchParams{Query: "  ", Limit: 20})
	if !errors.Is(err, api.ErrBadRequest) || !errors.Is(err, memory.ErrEmpty) {
		t.Errorf("blank query = %v, want bad_request wrapping memory.ErrEmpty", err)
	}
}
