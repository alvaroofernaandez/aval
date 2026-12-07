package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// A Codex session: two requests and a token count, in the rollout envelope.
const codexRollout = `{"type":"session_meta","payload":{"id":"s1","cwd":"/work"}}
{"type":"event_msg","payload":{"type":"user_message","message":"Add retries to the upload client."}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"total_tokens":90000},"model_context_window":200000}}}
{"type":"event_msg","payload":{"type":"user_message","message":"Cap the backoff."}}
`

// dialectRun runs one hook relay call with a payload whose transcript is
// rollout, and returns what it printed.
func dialectRun(t *testing.T, state, runtime, event, rollout string, payload map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	tr := filepath.Join(dir, "rollout.jsonl")
	writeFile(t, tr, rollout)
	payload["cwd"], payload["transcript_path"] = dir, tr
	if payload["session_id"] == "" {
		payload["session_id"] = "s1"
	}
	in, _ := json.Marshal(payload)
	env := map[string]string{"XDG_STATE_HOME": state}
	var out bytes.Buffer
	c := cmdIO{stdin: bytes.NewReader(in), stdout: &out, stderr: &bytes.Buffer{}, env: func(k string) string { return env[k] }}
	if err := runHook([]string{"relay", runtime, event}, c); err != nil {
		t.Fatalf("hook relay %s %s: %v", runtime, event, err)
	}
	return out.String()
}

func additionalContext(t *testing.T, out string) string {
	t.Helper()
	var o struct {
		H struct {
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &o); err != nil {
		t.Fatalf("output %q is not hook JSON: %v", out, err)
	}
	return o.H.Context
}

func TestDialect_Codex_SessionStartCompactInjectsCapsule(t *testing.T) {
	out := dialectRun(t, t.TempDir(), "codex", "SessionStart", codexRollout, map[string]string{"source": "compact"})
	got := additionalContext(t, out)
	for _, want := range []string{relay.CapsuleHeader, "Add retries to the upload client.", "Cap the backoff."} {
		if !strings.Contains(got, want) {
			t.Errorf("additionalContext lacks %q:\n%s", want, got)
		}
	}
}

// A9: a capsule shown to the person opens with the fixed header, so it is
// recognised as the relay's and never taken for a request later.
func TestDialect_Codex_CapsuleOpensWithTheFixedMarker(t *testing.T) {
	out := dialectRun(t, t.TempDir(), "codex", "SessionStart", codexRollout, map[string]string{"source": "compact"})
	if got := additionalContext(t, out); !strings.HasPrefix(got, relay.CapsuleHeader) {
		t.Fatalf("capsule does not open with %q:\n%s", relay.CapsuleHeader, got)
	}
}

// A2: a compaction no measurement announced is the relay all the same: the
// chain records it.
func TestDialect_CompactionWithoutEstimateIsRecordedAsTheRelay(t *testing.T) {
	state := t.TempDir()
	dialectRun(t, state, "codex", "SessionStart", codexRollout, map[string]string{"source": "compact"})
	store, _ := relayStore(func(k string) string { return map[string]string{"XDG_STATE_HOME": state}[k] })
	if chain, err := store.ReadChain("s1"); err != nil || chain.Epoch() != 1 {
		t.Fatalf("chain = %+v, %v; want one relay", chain, err)
	}
}

// A3: a second compaction with nothing new said since the first is refused by
// the no-progress brake: the capsule is not injected twice.
func TestDialect_RelayTooEarlyIsBraked(t *testing.T) {
	state := t.TempDir()
	p := map[string]string{"source": "compact"}
	dialectRun(t, state, "codex", "SessionStart", codexRollout, p)
	if out := dialectRun(t, state, "codex", "SessionStart", codexRollout, p); out != "" {
		t.Fatalf("second capsule with no progress: printed %q, want nothing", out)
	}
}

// A4 and the quiet paths: no source of a compaction, an event the dialect does
// not use, an unknown runtime or a relay switched off print nothing.
func TestDialect_StaysQuiet(t *testing.T) {
	for _, c := range []struct{ name, runtime, event, source string }{
		{"startup, not a compaction", "codex", "SessionStart", "startup"},
		{"unused event", "codex", "Stop", "compact"},
		{"runtime without a dialect", "mystery", "SessionStart", "compact"},
	} {
		if out := dialectRun(t, t.TempDir(), c.runtime, c.event, codexRollout, map[string]string{"source": c.source}); out != "" {
			t.Errorf("%s: printed %q, want nothing", c.name, out)
		}
	}
}

func TestDialect_Qwen_SteersTheSummaryAndInjectsAfterIt(t *testing.T) {
	rollout := "{\"role\":\"user\",\"content\":\"Add retries to the upload client.\"}\n{\"role\":\"user\",\"content\":\"Cap the backoff.\"}\n"
	state := t.TempDir()
	steer := additionalContext(t, dialectRun(t, state, "qwen", "PreCompact", rollout, map[string]string{"trigger": "auto"}))
	if !strings.Contains(steer, "Add retries to the upload client.") {
		t.Errorf("PreCompact does not steer with the first request:\n%s", steer)
	}
	after := additionalContext(t, dialectRun(t, state, "qwen", "SessionStart", rollout, map[string]string{"source": "compact"}))
	if !strings.Contains(after, "Cap the backoff.") {
		t.Errorf("SessionStart(compact) lacks the latest request:\n%s", after)
	}
}
