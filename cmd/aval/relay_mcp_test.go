package main

import (
	"strings"
	"testing"
	"time"
)

// relayMCPInput is a client that starts a chat, checkpoints and asks status.
const relayMCPInput = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"clientInfo":{"name":"mystery-agent"}}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"relay_checkpoint","arguments":{"objective":"port the parser","next_step":"run the tests"}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"relay_status","arguments":{}}}
`

func TestRelayMCP_ServesTheFloorAndNotifiesWithoutTheRules(t *testing.T) {
	started := fakeNotifier(t, nil)
	state := t.TempDir()
	r := runIn(t, map[string]string{"XDG_STATE_HOME": state}, relayMCPInput, "relay", "mcp")
	if r.code != 0 || r.stderr != "" {
		t.Fatalf("relay mcp: exit %d, stderr %q", r.code, r.stderr)
	}
	for _, want := range []string{`"serverInfo"`, `\"saved\":true`, `\"handoff\":\"pending\"`, `relay: ok`} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("stdout lacks %s:\n%s", want, r.stdout)
		}
	}
	if len(*started) != 1 || !strings.Contains((*started)[0][len((*started)[0])-1], "new chat") {
		t.Fatalf("notifier started %q, want one new-chat notice (A10: it fires whatever the model read)", *started)
	}
}

func TestRelayResumePrint_PrintsAPasteablePromptOnce(t *testing.T) {
	fakeNotifier(t, nil)
	env := map[string]string{"XDG_STATE_HOME": t.TempDir()}
	if r := runIn(t, env, "", "relay", "resume", "--print"); r.code == 0 || r.stdout != "" {
		t.Fatalf("no handoff: exit %d, stdout %q; want a failure and nothing printed", r.code, r.stdout)
	}
	runIn(t, env, relayMCPInput, "relay", "mcp")

	r := runIn(t, env, "", "relay", "resume", "--print")
	if r.code != 0 || !strings.Contains(r.stdout, "Continue the work") || !strings.Contains(r.stdout, "run the tests") {
		t.Fatalf("resume --print: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if again := runIn(t, env, "", "relay", "resume", "--print"); again.code == 0 || again.stdout != "" {
		t.Fatalf("second print: exit %d, stdout %q; the handoff is adopted once", again.code, again.stdout)
	}
}

func TestRelayResume_WithoutPrintStillUnpauses(t *testing.T) {
	env := map[string]string{"XDG_STATE_HOME": t.TempDir()}
	runIn(t, env, "", "relay", "pause")
	if r := runIn(t, env, "", "relay", "resume"); r.code != 0 {
		t.Fatalf("relay resume: exit %d, stderr %q", r.code, r.stderr)
	}
	if st := runIn(t, env, "", "relay", "status", "--json"); !strings.Contains(st.stdout, `"paused": false`) && !strings.Contains(st.stdout, `"paused":false`) {
		t.Fatalf("status after resume: %s", st.stdout)
	}
}

var _ = time.Second
