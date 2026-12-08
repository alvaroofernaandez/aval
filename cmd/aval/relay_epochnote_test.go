package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

// putEpochNote stores a note for the fixture's epoch, "session-a", written
// when the context held tokensAt tokens.
func putEpochNote(t *testing.T, state string, tokensAt int) {
	t.Helper()
	store := statefs.Store{Dir: filepath.Join(state, "aval", "relay")}
	if err := store.PutNote(statefs.Note{Epoch: "session-a", Text: "Next: wire the retry helper.", TokensAt: tokensAt}); err != nil {
		t.Fatal(err)
	}
}

func TestRelayCompact_AttachesTheEpochNote(t *testing.T) {
	state := t.TempDir()
	putEpochNote(t, state, 60_000)
	resp, _ := compact(t, state, relayFixture(t), nil)
	if resp.Action != relay.AnswerReplace || !strings.Contains(resp.Capsule, "## Note\nNext: wire the retry helper.") {
		t.Fatalf("got %+v, want a capsule with the epoch's note", resp)
	}
}

func TestRelayCompact_NoNoteLeavesTheCapsuleUnchanged(t *testing.T) {
	plain, _ := compact(t, t.TempDir(), relayFixture(t), nil)
	if strings.Contains(plain.Capsule, "## Note") {
		t.Fatalf("a capsule with no note holds a note section: %q", plain.Capsule)
	}
	stale := t.TempDir()
	putEpochNote(t, stale, 10_000) // the context grew 53k since: stale
	got, _ := compact(t, stale, relayFixture(t), nil)
	if got.Capsule != plain.Capsule {
		t.Fatalf("a stale note changed the capsule:\n%q\nwant\n%q", got.Capsule, plain.Capsule)
	}
}
