package acp

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

func upd(t *testing.T, v map[string]any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func chunk(t *testing.T, text string) json.RawMessage {
	return upd(t, map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": text}})
}

func TestTracker_UsageUpdateIsAnExactReading(t *testing.T) {
	tr := newTracker("gemini")
	tr.observe(upd(t, map[string]any{"sessionUpdate": "usage_update", "used": 30000, "size": 200000}))
	tr.observe(upd(t, map[string]any{"sessionUpdate": "usage_update", "used": 90000, "size": 200000}))
	got := tr.reading()
	want := relay.Reading{Tokens: 90000, Window: 200000, ErrPct: 0.02, FloorTokens: 30000, Source: relay.SourceExact}
	if got != want {
		t.Fatalf("reading = %+v, want %+v (floor is the first reading of the session)", got, want)
	}
}

func TestTracker_NoUsageUpdateEstimatesFromTheStream(t *testing.T) {
	tr := newTracker("gemini")
	tr.addPrompt(strings.Repeat("p", 1750))
	tr.observe(chunk(t, strings.Repeat("a", 1750)))
	got := tr.reading()
	if got.Source != relay.SourceTranscript || got.Tokens != 2000 {
		t.Fatalf("reading = %+v, want a transcript estimate of 2000 tokens (3500 chars at 1.75)", got)
	}
}

func TestTracker_FilesNewestFirstWithoutDuplicates(t *testing.T) {
	tr := newTracker("x")
	for _, p := range []string{"a.go", "b.go", "a.go"} {
		tr.observe(upd(t, map[string]any{"sessionUpdate": "tool_call", "toolCallId": p, "kind": "edit", "locations": []map[string]string{{"path": p}}}))
	}
	tr.observe(upd(t, map[string]any{"sessionUpdate": "tool_call", "toolCallId": "r", "kind": "read", "locations": []map[string]string{{"path": "c.go"}}}))
	if got, want := tr.files(), []string{"a.go", "b.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("files = %v, want %v (reads do not count)", got, want)
	}
}

func TestTracker_TailKeepsTheLatestMessagesWithinBudget(t *testing.T) {
	tr := newTracker("x")
	tr.observe(chunk(t, strings.Repeat("o", 3500))) // one message of 2000 tokens
	tr.observe(upd(t, map[string]any{"sessionUpdate": "tool_call", "toolCallId": "t"}))
	tr.observe(chunk(t, "new "))
	tr.observe(chunk(t, "words")) // chunks of one message join
	got := tr.tail(100)
	if want := []string{"new words"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("tail = %q, want %q", got, want)
	}
}

func TestTracker_RestartForgetsSizeKeepsFiles(t *testing.T) {
	tr := newTracker("x")
	tr.observe(upd(t, map[string]any{"sessionUpdate": "usage_update", "used": 90000, "size": 200000}))
	tr.observe(upd(t, map[string]any{"sessionUpdate": "tool_call", "toolCallId": "e", "kind": "edit", "locations": []map[string]string{{"path": "a.go"}}}))
	tr.restart()
	if got := tr.reading(); got.Source != relay.SourceTranscript || got.Tokens != 0 {
		t.Fatalf("reading after restart = %+v, want an empty estimate", got)
	}
	if got := tr.files(); len(got) != 1 {
		t.Fatalf("files after restart = %v, want the edited file kept", got)
	}
}
