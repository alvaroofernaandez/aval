package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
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

// relayLog reads `aval relay log --json` for a state directory.
func relayLog(t *testing.T, state string) []statefs.Metric {
	t.Helper()
	r := runIn(t, map[string]string{"XDG_STATE_HOME": state, "AVAL_NO_UPDATE_CHECK": "1"}, "", "relay", "log", "--json")
	var got []statefs.Metric
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("log is not JSON: %q (%v)", r.stdout, err)
	}
	return got
}

// A measure answer is journaled with the window aval read, so a wrong window
// shows in `aval relay log` (spike S1 of #321 left no trace).
func TestRelayCompact_MeasureAnswerIsLogged(t *testing.T) {
	state := t.TempDir()
	in := `{"version":1,"event":"measure","session_id":"relay-abc","usage":{"tokens":145000,"window":233000},` +
		`"messages":[{"handle":"h1","role":"user","text":"Write","toolUses":[]}]}`
	resp, _ := compact(t, state, in, nil)
	got := relayLog(t, state)
	if len(got) != 1 {
		t.Fatalf("log holds %d lines, want 1", len(got))
	}
	m := got[0]
	if m.Trigger != "measure" || m.Before != 145000 || !strings.HasPrefix(m.Action, resp.Action) || !strings.Contains(m.Action, "233k") {
		t.Errorf("logged %+v, want trigger measure, 145000 tokens, the answer %q and the 233k window", m, resp.Action)
	}
}

// A compaction the host refused is journaled with its reason.
func TestRelayCompact_RefusalIsLogged(t *testing.T) {
	state := t.TempDir()
	in := `{"version":1,"event":"compact_refused","session_id":"relay-abc","usage":{"tokens":145000,"window":233000},` +
		`"reason":"cannot compact while a turn runs\nsecond line","messages":[]}`
	compact(t, state, in, nil)
	got := relayLog(t, state)
	if len(got) != 1 {
		t.Fatalf("log holds %d lines, want 1", len(got))
	}
	if m := got[0]; m.Trigger != "plugin" || m.Action != "refused: cannot compact while a turn runs second line" {
		t.Errorf("logged %+v, want trigger plugin and the one-line reason", m)
	}
}

// A compact answer other than replace is journaled with its action and reason,
// so a compaction aval let pass shows why (#348: S1 left no trace).
func TestRelayCompact_PassthroughAnswerIsLogged(t *testing.T) {
	state := t.TempDir()
	in := `{"version":1,"event":"compact","trigger":"plugin","session_id":"relay-abc","usage":{"tokens":145000,"window":233000},` +
		`"messages":[{"handle":"h1","role":"user","text":"Write","toolUses":[]}]}`
	resp, _ := compact(t, state, in, nil)
	got := relayLog(t, state)
	if len(got) != 1 {
		t.Fatalf("log holds %d lines, want 1", len(got))
	}
	if m := got[0]; m.Trigger != "plugin" || m.Before != 145000 || !strings.HasPrefix(m.Action, relay.AnswerPassthrough) || !strings.Contains(m.Action, resp.Reason) {
		t.Errorf("logged %+v, want trigger plugin, 145000 tokens and passthrough with reason %q", m, resp.Reason)
	}
}

// A disabled relay writes nothing.
func TestRelayCompact_DisabledLogsNothing(t *testing.T) {
	state := t.TempDir()
	in := `{"version":1,"event":"measure","session_id":"relay-abc","usage":{"tokens":145000,"window":233000},"messages":[]}`
	compact(t, state, in, map[string]string{"AVAL_RELAY": "0"})
	if got := relayLog(t, state); len(got) != 0 {
		t.Errorf("log holds %+v, want none", got)
	}
}
