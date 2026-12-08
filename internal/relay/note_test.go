package relay

import (
	"strings"
	"testing"
)

func TestNote_StaleWhenTranscriptMovedTooFar(t *testing.T) {
	if got := NoteSkip(100_000, 100_000+NoteMaxGrowth+1, 10); got != NoteSkipStale {
		t.Errorf("moved past the limit: got %q, want %q", got, NoteSkipStale)
	}
	if got := NoteSkip(100_000, 100_000+NoteMaxGrowth, 10); got != "" {
		t.Errorf("moved exactly the limit: got %q, want the note kept", got)
	}
}

func TestNote_SkippedNearRateLimit(t *testing.T) {
	if got := NoteSkip(100_000, 100_000, NoteRateLimitPct); got != NoteSkipRateLimit {
		t.Errorf("at %d%% used: got %q, want %q", NoteRateLimitPct, got, NoteSkipRateLimit)
	}
	if got := NoteSkip(100_000, 100_000, NoteRateUnknown); got != "" {
		t.Errorf("rate limit unknown: got %q, want the note kept", got)
	}
}

func TestNote_Parse300Words(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("word ", MaxNoteWords+50))
	got, ok := ParseNote(long)
	if !ok || len(strings.Fields(got)) != MaxNoteWords {
		t.Fatalf("got %d words, ok %v; want %d words", len(strings.Fields(got)), ok, MaxNoteWords)
	}
	if _, ok := ParseNote("  \n "); ok {
		t.Error("a blank note must be rejected")
	}
	key := "sk-" + strings.Repeat("a", 30)
	if got, _ := ParseNote("use " + key + " next"); strings.Contains(got, key) {
		t.Errorf("credential kept in the note: %q", got)
	}
}
