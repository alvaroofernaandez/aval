package relay

import "strings"

// The precomputed handoff note (issue #71) is opt-in (`relay.note`, off by
// default) and never a prerequisite: a missing, stale or late note leaves the
// capsule exactly as it was. These are the pure rules; the background model
// call that writes the note runs outside every hook.

// MaxNoteWords bounds a note.
const MaxNoteWords = 300

// NoteMaxGrowth is how many tokens the transcript may grow after the note was
// written before the note is stale. Provisional, to be calibrated.
const NoteMaxGrowth = 20_000

// NoteRateLimitPct is the share of the rate limit used from which no note is
// asked for or kept: it would spend what the person has left.
const NoteRateLimitPct = 95

// NoteRateUnknown is the rate-limit reading when the runtime reports none.
const NoteRateUnknown = -1

// Reasons a note is skipped.
const (
	NoteSkipStale     = "stale"
	NoteSkipRateLimit = "rate-limit"
)

// NotePrompt is the instruction the background fork gets.
const NotePrompt = "Write a handoff note for the session that continues this work, at most 300 words: " +
	"the exact next step, the decisions taken and why, pitfalls hit, and dead ends not to retry. " +
	"Plain text, no preamble, no credentials."

// WantNote reports whether a clear should ask for a note: relay.note is on, the
// adapter can fork in the background and the rate limit leaves room.
func WantNote(on bool, caps Capabilities, ratePct int) bool {
	return on && caps.Fork && ratePct < NoteRateLimitPct
}

// NoteSkip returns why a note written at tokensAt should not be used with the
// context at tokensNow and ratePct of the rate limit used, or "" to use it.
func NoteSkip(tokensAt, tokensNow, ratePct int) string {
	switch {
	case ratePct >= NoteRateLimitPct:
		return NoteSkipRateLimit
	case tokensNow-tokensAt > NoteMaxGrowth:
		return NoteSkipStale
	}
	return ""
}

// ParseNote cleans a model's note: credentials masked, at most MaxNoteWords
// words. A blank note is not a note.
func ParseNote(raw string) (string, bool) {
	words := strings.Fields(Redact(raw))
	if len(words) == 0 {
		return "", false
	}
	if len(words) > MaxNoteWords {
		words = words[:MaxNoteWords]
	}
	return strings.Join(words, " "), true
}
