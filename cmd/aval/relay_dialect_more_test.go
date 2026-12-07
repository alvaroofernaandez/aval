package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// A session in the generic transcript shape (unverified for these runtimes).
const genericRollout = "{\"role\":\"user\",\"content\":\"Add retries to the upload client.\"}\n{\"role\":\"user\",\"content\":\"Cap the backoff.\"}\n"

// field reads one top-level string field of a hook's JSON output.
func field(t *testing.T, out, key string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("output %q is not JSON: %v", out, err)
	}
	s, _ := m[key].(string)
	return s
}

func wantCapsule(t *testing.T, got string) {
	t.Helper()
	for _, w := range []string{relay.CapsuleHeader, "Add retries to the upload client.", "Cap the backoff."} {
		if !strings.Contains(got, w) {
			t.Errorf("capsule lacks %q:\n%s", w, got)
		}
	}
}

// A8: the capsule of a compaction is delivered once; the next event of the
// same epoch finds nothing pending.
func TestDialect_Cursor_StopFollowsUpOncePerCompaction(t *testing.T) {
	state := t.TempDir()
	if out := dialectRun(t, state, "cursor", "preCompact", genericRollout, map[string]string{"trigger": "auto"}); out != "" {
		t.Fatalf("preCompact printed %q, want nothing", out)
	}
	wantCapsule(t, field(t, dialectRun(t, state, "cursor", "stop", genericRollout, map[string]string{"status": "completed"}), "followup_message"))
	if again := dialectRun(t, state, "cursor", "stop", genericRollout, map[string]string{"status": "completed"}); again != "" {
		t.Fatalf("second stop printed %q, want nothing", again)
	}
}

func TestDialect_Cursor_StopWithoutCompactionStaysQuiet(t *testing.T) {
	if out := dialectRun(t, t.TempDir(), "cursor", "stop", genericRollout, map[string]string{}); out != "" {
		t.Fatalf("printed %q, want nothing", out)
	}
}

func TestDialect_Copilot_AgentStopBlocksOnceWithTheCapsule(t *testing.T) {
	state := t.TempDir()
	dialectRun(t, state, "copilot", "preCompact", genericRollout, map[string]string{})
	out := dialectRun(t, state, "copilot", "agentStop", genericRollout, map[string]string{})
	if field(t, out, "decision") != "block" {
		t.Fatalf("decision of %q, want block", out)
	}
	wantCapsule(t, field(t, out, "reason"))
	if again := dialectRun(t, state, "copilot", "agentStop", genericRollout, map[string]string{}); again != "" {
		t.Fatalf("second agentStop printed %q, want nothing", again)
	}
}

func TestDialect_Copilot_SessionStartUsesTheTopLevelField(t *testing.T) {
	state := t.TempDir()
	dialectRun(t, state, "copilot", "preCompact", genericRollout, map[string]string{})
	wantCapsule(t, field(t, dialectRun(t, state, "copilot", "sessionStart", genericRollout, map[string]string{}), "additionalContext"))
}

func TestDialect_Gemini_InjectsOnTheNextPromptOnce(t *testing.T) {
	state := t.TempDir()
	dialectRun(t, state, "gemini", "PreCompress", genericRollout, map[string]string{"trigger": "auto"})
	out := dialectRun(t, state, "gemini", "BeforeAgent", genericRollout, map[string]string{})
	wantCapsule(t, additionalContext(t, out))
	if again := dialectRun(t, state, "gemini", "BeforeAgent", genericRollout, map[string]string{}); again != "" {
		t.Fatalf("second BeforeAgent printed %q, want nothing", again)
	}
}

// Every other dialect: a compaction is observed, the capsule is delivered once
// on the next delivery event, in whatever shape the runtime takes. Event names
// and shapes are documentation claims (spikes not run).
func TestDialect_OthersDeliverOncePerCompaction(t *testing.T) {
	for _, c := range []struct{ runtime, observe, deliver string }{
		{"kimi", "PreCompact", "UserPromptSubmit"},
		{"windsurf", "pre_compact", "pre_user_prompt"},
		{"antigravity", "preCompact", "beforeModel"},
		{"kiro", "preCompact", "userPromptSubmit"},
		{"trae", "PreCompact", "UserPromptSubmit"},
	} {
		t.Run(c.runtime, func(t *testing.T) {
			state := t.TempDir()
			if out := dialectRun(t, state, c.runtime, c.deliver, genericRollout, map[string]string{}); out != "" {
				t.Fatalf("deliver before a compaction printed %q, want nothing", out)
			}
			dialectRun(t, state, c.runtime, c.observe, genericRollout, map[string]string{})
			out := dialectRun(t, state, c.runtime, c.deliver, genericRollout, map[string]string{})
			wantCapsule(t, out)
			if again := dialectRun(t, state, c.runtime, c.deliver, genericRollout, map[string]string{}); again != "" {
				t.Fatalf("second delivery printed %q, want nothing", again)
			}
		})
	}
}

// Kiro reads plain stdout: the capsule is the whole output, not JSON.
func TestDialect_Kiro_PrintsThePlainCapsule(t *testing.T) {
	state := t.TempDir()
	dialectRun(t, state, "kiro", "preCompact", genericRollout, map[string]string{})
	out := dialectRun(t, state, "kiro", "userPromptSubmit", genericRollout, map[string]string{})
	if !strings.HasPrefix(out, relay.CapsuleHeader) {
		t.Fatalf("output does not open with the capsule header:\n%s", out)
	}
}
