package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

func noteStore(t *testing.T) statefs.Store {
	t.Helper()
	return statefs.Store{Dir: filepath.Join(t.TempDir(), "relay"), Alive: func(int, int64) bool { return false }}
}

var noteAt = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

func lastMetric(t *testing.T, s statefs.Store) statefs.Metric {
	t.Helper()
	ms, err := s.ReadMetrics()
	if err != nil || len(ms) != 1 {
		t.Fatalf("metrics %+v (%v), want exactly one line", ms, err)
	}
	return ms[0]
}

func TestNote_StoredAndMeasured(t *testing.T) {
	s := noteStore(t)
	ingestNote(s, noteReport{
		Epoch: "relay-a", Text: "next: run the tests", TokensAt: 120_000, TokensNow: 125_000,
		CostUSD: 0.042, LatencyMs: 3100, CacheRead: 118_000, CacheCreation: 2_000,
	}, "/repo", noteAt)
	n, ok := s.ReadNote("relay-a")
	if !ok || n.Text != "next: run the tests" || n.TokensAt != 120_000 {
		t.Fatalf("stored note %+v, %v", n, ok)
	}
	m := lastMetric(t, s)
	want := statefs.NoteStats{State: "ready", CostUSD: 0.042, LatencyMs: 3100, CacheRead: 118_000, CacheCreation: 2_000, Words: 4}
	if m.Trigger != "note" || m.Note == nil || *m.Note != want {
		t.Fatalf("metric %+v note %+v, want trigger note with %+v", m, m.Note, want)
	}
}

func TestNote_SkippedOrFailedIsRecordedNotStored(t *testing.T) {
	for _, c := range []struct {
		name  string
		in    noteReport
		state string
	}{
		{"stale", noteReport{Epoch: "e", Text: "x y", TokensAt: 100_000, TokensNow: 100_000 + relay.NoteMaxGrowth + 1}, "skipped:" + relay.NoteSkipStale},
		{"rate limit", noteReport{Epoch: "e", Text: "x y", TokensAt: 100_000, RatePct: relay.NoteRateLimitPct}, "skipped:" + relay.NoteSkipRateLimit},
		{"fork failed", noteReport{Epoch: "e", Error: "fork refused", CostUSD: 0.01}, "failed"},
		{"blank text", noteReport{Epoch: "e", Text: "  "}, "failed"},
	} {
		s := noteStore(t)
		ingestNote(s, c.in, "", noteAt)
		if _, ok := s.ReadNote("e"); ok {
			t.Errorf("%s: a note must not be stored", c.name)
		}
		if m := lastMetric(t, s); m.Note == nil || m.Note.State != c.state {
			t.Errorf("%s: metric %+v, want state %q", c.name, m.Note, c.state)
		}
	}
}

func TestRelayNote_CommandNeverFails(t *testing.T) {
	state := t.TempDir()
	env := map[string]string{"XDG_STATE_HOME": state, "AVAL_RELAY": "1"}
	ok := `{"version":1,"session_id":"relay-a","text":"next step","tokens_at":120000}`
	for _, in := range []string{ok, "nope", "", `{"version":9}`, `{"version":1,"session_id":"../x","text":"a"}`} {
		if r := runIn(t, env, in, "relay", "note"); r.code != 0 || r.stdout != "" {
			t.Errorf("%q: exit %d stdout %q, want exit 0 and no output", in, r.code, r.stdout)
		}
	}
	s := statefs.Store{Dir: filepath.Join(state, "aval", "relay")}
	if n, found := s.ReadNote("relay-a"); !found || strings.TrimSpace(n.Text) != "next step" {
		t.Fatalf("note %+v, %v: the command must store a valid report", n, found)
	}
}
