package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"
)

// replayLine is one message an agent sent, as JSON-RPC on the wire.
type replayLine struct {
	ID     *json.RawMessage `json:"id"`
	Method string           `json:"method"`
	Params json.RawMessage  `json:"params"`
}

// TestProxy_Replay plays a turn's agent messages through the proxy: each one
// reaches the client with the same bytes once compacted, _meta and unknown
// members included.
// testdata/synthetic-turn.jsonl is hand-written, not captured from a real
// agent (#418: no authenticated ACP agent was available); its top-level params
// keys are sorted because rewrite re-marshals that level.
func TestProxy_Replay(t *testing.T) {
	lines := readReplay(t, "testdata/synthetic-turn.jsonl")
	e, _ := startProxy(t, func(a *fakeAgent, s, _ string, _ <-chan struct{}) string {
		for _, l := range lines {
			if l.ID == nil {
				_ = a.conn.Notify(l.Method, l.Params)
				continue
			}
			var out json.RawMessage
			if err := a.conn.Call(context.Background(), l.Method, l.Params, &out); err != nil {
				t.Errorf("%s: %v", l.Method, err)
			}
		}
		return "end_turn"
	}, ProxyConfig{})
	id := e.open(t)
	if id != "s1" {
		t.Fatalf("client session = %q, want s1, the id the fixture uses", id)
	}
	e.prompt(t, id, "go")

	var wantNotes, wantAsks []json.RawMessage
	for _, l := range lines {
		var b bytes.Buffer
		if err := json.Compact(&b, l.Params); err != nil {
			t.Fatal(err)
		}
		if l.ID == nil {
			wantNotes = append(wantNotes, b.Bytes())
		} else {
			wantAsks = append(wantAsks, b.Bytes())
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	assertSameLines(t, "session/update", e.notes, wantNotes)
	assertSameLines(t, "request", e.asks, wantAsks)
}

func readReplay(t *testing.T, path string) []replayLine {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []replayLine
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var l replayLine
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		out = append(out, l)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func assertSameLines(t *testing.T, kind string, got, want []json.RawMessage) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("client got %d %s messages, want %d", len(got), kind, len(want))
	}
	for i := range want {
		if !bytes.Equal(got[i], want[i]) {
			t.Errorf("%s %d:\n got %s\nwant %s", kind, i, got[i], want[i])
		}
	}
}
