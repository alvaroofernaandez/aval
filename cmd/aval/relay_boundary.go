package main

import (
	"encoding/json"
	"io"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/claudemod"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

// triggerBoundary is the trigger of a boundary clear in metrics.jsonl, apart
// from the compaction triggers (auto, manual).
const triggerBoundary = "boundary"

const reasonRecent = "recent" // a relay just happened: no second clear on its heels

// boundaryRecent is how recent a journal entry must be to hold a boundary
// clear back, so a compaction relay and a boundary clear never double up.
const boundaryRecent = time.Minute

// relayBoundary answers the mod's turn.complete (relay-autoclear T4): clear
// the session now, or not. A hot path like compact: it reads no config and
// starts no process, and anything unexpected answers none with exit 0, so a
// boundary never clears on an error.
func relayBoundary(c cmdIO) error {
	out, err := json.Marshal(boundaryAnswer(c))
	if err != nil {
		out = []byte(`{"version":1,"action":"none"}`)
	}
	_, err = c.stdout.Write(append(out, '\n'))
	return err
}

func boundaryNone(reason string) relay.BoundaryAnswer {
	return relay.BoundaryAnswer{Version: relay.ProtocolVersion, Action: relay.AnswerNone, Reason: reason}
}

func boundaryAnswer(c cmdIO) relay.BoundaryAnswer {
	if c.env("AVAL_RELAY") != "1" {
		return boundaryNone(relay.ReasonDisabled)
	}
	var req relay.BoundaryRequest
	raw, err := io.ReadAll(io.LimitReader(c.stdin, maxRelayInput))
	if err != nil || json.Unmarshal(raw, &req) != nil {
		return boundaryNone(relay.ReasonMalformed)
	}
	a := relayPolicy(c.env).DecideBoundary(true, req)
	if a.Action != relay.AnswerClear {
		return a
	}
	note := c.env(envRelayNote) == "1"
	if store, ok := relayStore(c.env); ok {
		if on, set := store.Note(); set {
			note = on
		}
		if root, err := relayRoot(); err == nil && store.Paused(root) {
			return boundaryNone(reasonPaused)
		}
		if store.RelayedSince(time.Now().Add(-boundaryRecent)) {
			return boundaryNone(reasonRecent)
		}
		recordBoundary(store, req, a.Reason, time.Now())
	}
	// The note switch is the relay state relay.note.set and enable write, else
	// AVAL_RELAY_NOTE from the live settings; this hook never reads the config.
	// The fork itself runs in the mod, after this answer, never on this path.
	if relay.WantNote(note, claudemod.Capabilities, req.RatePct) {
		a.NotePrompt = relay.NotePrompt
	}
	return a
}

// recordBoundary logs a clear to metrics.jsonl so `aval relay log` shows it.
// It writes no journal entry: one this recent would make SessionStart take the
// clear for a mod relay and skip the handoff capsule the clear depends on. The
// tokens after are unknown here (the new session measures itself), so they
// stay 0. A failure does not change the answer.
func recordBoundary(store statefs.Store, req relay.BoundaryRequest, signal string, now time.Time) {
	repo, _ := relayRoot()
	_ = store.AppendMetric(statefs.Metric{
		At: now, Session: "boundary", Trigger: relay.BoundaryTrigger(signal), Action: relay.AnswerClear,
		Source: claudemod.Source, Before: req.Tokens, Repo: repo,
	})
}
