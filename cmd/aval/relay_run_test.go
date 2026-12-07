package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay/adapter/jsonrpc"
)

// stubAgent is an ACP agent in the test process: its first session fills the
// context past the hard threshold and waits for the cancel, the next ones end.
func stubAgent(t *testing.T, prompts *[]string) func([]string, string, io.Writer) (agentProc, error) {
	t.Helper()
	return func(_ []string, _ string, _ io.Writer) (agentProc, error) {
		fromAgent, agentOut := io.Pipe()
		agentIn, toAgent := io.Pipe()
		var mu sync.Mutex
		n := 0
		cancelled := make(chan struct{})
		var conn *jsonrpc.Conn
		conn = jsonrpc.New(agentIn, agentOut, jsonrpc.Options{
			Notify: func(method string, _ json.RawMessage) {
				if method == "session/cancel" {
					close(cancelled)
				}
			},
			Request: func(method string, params json.RawMessage) (any, error) {
				switch method {
				case "initialize":
					return map[string]any{"protocolVersion": 1}, nil
				case "session/new":
					mu.Lock()
					defer mu.Unlock()
					n++
					return map[string]any{"sessionId": fmt.Sprintf("s%d", n)}, nil
				case "session/close":
					return map[string]any{}, nil
				case "session/prompt":
					var p struct {
						SessionID string
						Prompt    []struct{ Text string }
					}
					_ = json.Unmarshal(params, &p)
					mu.Lock()
					*prompts = append(*prompts, p.Prompt[0].Text)
					mu.Unlock()
					if p.SessionID != "s1" {
						return map[string]any{"stopReason": "end_turn"}, nil
					}
					_ = conn.Notify("session/update", map[string]any{"sessionId": "s1", "update": map[string]any{"sessionUpdate": "usage_update", "used": 20_000, "size": 1_000_000}})
					_ = conn.Notify("session/update", map[string]any{"sessionId": "s1", "update": map[string]any{"sessionUpdate": "usage_update", "used": 250_000, "size": 1_000_000}})
					select {
					case <-cancelled:
						return map[string]any{"stopReason": "cancelled"}, nil
					case <-time.After(10 * time.Second):
						return map[string]any{"stopReason": "end_turn"}, nil
					}
				}
				return nil, jsonrpc.ErrMethodNotFound
			},
		})
		stop := func() error { agentOut.Close(); toAgent.Close(); return nil }
		return agentProc{r: fromAgent, w: toAgent, stop: stop}, nil
	}
}

func TestRelayRun_RelaysIntoANewSessionAndRecordsTheChain(t *testing.T) {
	var prompts []string
	var out, errb bytes.Buffer
	env := envMap(withHomeVars(map[string]string{"XDG_STATE_HOME": t.TempDir()}))
	c := cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, env: env, agent: stubAgent(t, &prompts)}
	if err := runRelay([]string{"run", "--task", "port the parser", "--", "stub-agent", "--acp"}, uiFlags{}, c); err != nil {
		t.Fatalf("relay run: %v (stderr %q)", err, errb.String())
	}
	if len(prompts) != 2 || prompts[0] != "port the parser" || !strings.Contains(prompts[1], "port the parser") || !strings.Contains(prompts[1], "# aval relay capsule") {
		t.Fatalf("prompts = %q, want the task, then a capsule that carries it", prompts)
	}
	store, _ := relayStore(env)
	chain, err := store.ReadChain("acp-stub-agent-s1")
	if err != nil || len(chain.Links) != 1 || chain.Links[0].SessionID != "s1" {
		t.Fatalf("chain = %+v, %v; want one link of s1 under the runtime's own key (A14)", chain, err)
	}
}

func TestRelayRun_UsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"run"},
		{"run", "--task", "x"},
		{"run", "--task", "x", "--"},
		{"run", "--bogus", "--", "agent"},
		{"run", "--", "agent"}, // no task on stdin either
	} {
		c := cmdIO{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, env: envMap(nil)}
		err := runRelay(args, uiFlags{}, c)
		var u *usageError
		if !errors.As(err, &u) {
			t.Errorf("%v: err = %v, want a usage error", args, err)
		}
	}
}
