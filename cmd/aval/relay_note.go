package main

import (
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/claudemod"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

// triggerNote is the trigger of the metrics line a note request leaves.
const triggerNote = "note"

// noteReport is what the mod sends when its background fork ends, or fails.
type noteReport struct {
	Version       int     `json:"version"`
	Epoch         string  `json:"session_id"`
	Text          string  `json:"text"`
	Error         string  `json:"error,omitempty"`
	TokensAt      int     `json:"tokens_at"`
	TokensNow     int     `json:"tokens_now,omitempty"`
	RatePct       int     `json:"rate_pct,omitempty"`
	CostUSD       float64 `json:"cost_usd,omitempty"`
	LatencyMs     int     `json:"latency_ms,omitempty"`
	CacheRead     int     `json:"cache_read_input_tokens,omitempty"`
	CacheCreation int     `json:"cache_creation_input_tokens,omitempty"`
}

// relayNote stores the note a background fork produced, per epoch, and
// records what it cost. It runs after the mod's fork ended, never inside the
// clear: like the other relay commands it reads no config, starts no process
// and never fails, so a bad report leaves the relay as it was.
func relayNote(c cmdIO) error {
	var in noteReport
	raw, err := io.ReadAll(io.LimitReader(c.stdin, maxRelayInput))
	if err != nil || json.Unmarshal(raw, &in) != nil || in.Version != relay.ProtocolVersion {
		return nil
	}
	if store, ok := relayStore(c.env); ok {
		repo, _ := relayRoot()
		ingestNote(store, in, repo, time.Now())
	}
	return nil
}

// ingestNote applies the note rules to a finished fork, stores a usable note
// for its epoch and appends the metrics line. Every failure is swallowed.
func ingestNote(store statefs.Store, in noteReport, repo string, now time.Time) {
	stats := &statefs.NoteStats{
		CostUSD: in.CostUSD, LatencyMs: in.LatencyMs, CacheRead: in.CacheRead, CacheCreation: in.CacheCreation,
	}
	text, ok := relay.ParseNote(in.Text)
	switch skip := relay.NoteSkip(in.TokensAt, max(in.TokensNow, in.TokensAt), in.RatePct); {
	case in.Error != "" || !ok:
		stats.State = "failed"
	case skip != "":
		stats.State = "skipped:" + skip
	default:
		stats.State, stats.Words = "ready", len(strings.Fields(text))
		if store.PutNote(statefs.Note{Epoch: in.Epoch, Text: text, TokensAt: in.TokensAt, At: now}) != nil {
			stats.State = "failed"
		}
	}
	_ = store.AppendMetric(statefs.Metric{
		At: now, Session: in.Epoch, Trigger: triggerNote, Action: "note " + stats.State,
		Source: claudemod.Source, Before: in.TokensAt, Repo: repo, Note: stats,
	})
}
