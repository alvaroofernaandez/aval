package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/facts"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/transcript"
	"github.com/alvaroofernaandez/aval/internal/relay/runtime/hookdialect"
)

// pendingKey names the injection a compaction leaves for the next hook.
const pendingKey = "relay-inject"

// pendingWindow is how long a compaction's injection waits for its hook.
const pendingWindow = 10 * time.Minute

// relayDialect is `aval hook relay <runtime> <event>`: the one entry point of
// the command-hook runtimes (#69). A hot path (ADR 0007): an event that is not
// a compaction or a delivery point reads nothing and prints nothing, and
// whatever goes wrong the runtime carries on as it would. It reads no config:
// the relay is opt-in, so its hook entry exists only while `aval relay enable`
// is on (installed by sync), and AVAL_RELAY=0 or a pause silence it.
func relayDialect(args []string, c cmdIO) {
	if len(args) != 2 || c.env("AVAL_RELAY") == "0" {
		return
	}
	d, ok := hookdialect.All[args[0]]
	ev, known := d.Events[args[1]]
	if !ok || !known {
		return
	}
	raw, err := io.ReadAll(io.LimitReader(c.stdin, 1<<20))
	if err != nil {
		return
	}
	in, err := hookdialect.Decode(d, raw)
	if err != nil || in.Transcript == "" {
		return
	}
	store, ok := relayStore(c.env)
	if !ok || store.Paused(repoRootOr(in.CWD)) {
		return
	}
	now := time.Now()
	switch ev.Kind {
	case hookdialect.Observe:
		if in.Session != "" {
			_ = store.NoteBlock(in.Session, pendingKey, now)
		}
		if ev.Steer {
			if cap, _, ok := dialectCapsule(d, in); ok {
				_, _ = c.stdout.Write(hookdialect.Encode(args[1], ev, relay.SteerText(cap)))
			}
		}
	case hookdialect.Deliver:
		dialectDeliver(args[1], ev, d, in, store, c, now)
	}
}

// dialectDeliver prints the capsule once per compaction: where the runtime
// says the source is a compaction, or when an observed compaction is pending.
// The brakes can refuse it.
func dialectDeliver(event string, ev hookdialect.Event, d hookdialect.Dialect, in hookdialect.Input, store statefs.Store, c cmdIO, now time.Time) {
	switch {
	case ev.Source != "" && in.Source != ev.Source:
		return
	case ev.Source == "" && !store.TakeBlock(in.Session, pendingKey, pendingWindow, now):
		return
	}
	cap, turns, ok := dialectCapsule(d, in)
	if !ok {
		return
	}
	chain, err := store.ReadChain(in.Session)
	if err != nil {
		return
	}
	sum := sha256.Sum256([]byte(cap.LastPrompt + strconv.Itoa(turns)))
	attempt := relay.Attempt{Fingerprint: hex.EncodeToString(sum[:8]), Turn: turns}
	if relayBrakes(c.env).Check(chain, attempt) != relay.BrakeNone {
		return
	}
	_ = store.AppendLink(in.Session, relay.Link{SessionID: in.Session, Fingerprint: attempt.Fingerprint, Turn: attempt.Turn})
	cap.Repo = facts.Repo(in.CWD)
	_, _ = c.stdout.Write(hookdialect.Encode(event, ev, relay.Render(cap, relayPolicy(c.env).CapsuleTokens)))
}

// dialectCapsule reads the session transcript into the capsule facts and the
// number of requests so far. A transcript with no request has no capsule.
func dialectCapsule(d hookdialect.Dialect, in hookdialect.Input) (relay.Capsule, int, bool) {
	f, err := os.Open(in.Transcript)
	if err != nil {
		return relay.Capsule{}, 0, false
	}
	defer f.Close()
	facts := transcript.Since(d.Format, f, 0)
	cap := facts.Capsule()
	return cap, len(facts.Prompts), cap.FirstPrompt != ""
}
