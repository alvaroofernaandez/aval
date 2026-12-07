package main

import (
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// The mod's turn-boundary trigger sends a measure envelope to `relay compact`.
func TestRelayCompact_MeasureAtTheHardThresholdSaysRelay(t *testing.T) {
	in := func(tokens string) string {
		return `{"version":1,"event":"measure","session_id":"relay-abc","usage":{"tokens":` + tokens + `,"window":1000000},` +
			`"messages":[{"handle":"h1","role":"user","text":"Write","toolUses":[]},{"handle":"h2","role":"assistant","text":"Done","toolUses":[]}]}`
	}
	if resp, _ := compact(t, t.TempDir(), in("210000"), nil); resp.Action != relay.AnswerRelay {
		t.Errorf("210000 tokens: got %+v, want relay", resp)
	}
	if resp, _ := compact(t, t.TempDir(), in("60000"), nil); resp.Action != relay.AnswerNone {
		t.Errorf("60000 tokens: got %+v, want none", resp)
	}
}
