package acp

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/jsonrpc"
)

// editor is the client side of a proxy: it records what the proxy sends it.
type editor struct {
	conn   *jsonrpc.Conn
	mu     sync.Mutex
	seen   []string          // sessionId of each session/update
	notes  []json.RawMessage // params of each session/update
	relays []json.RawMessage // params of each _aval/relay
	asks   []json.RawMessage
	pick   string // optionId it answers a permission request with
}

// startProxy runs a Proxy between a fake agent and an editor.
func startProxy(t *testing.T, onPrompt func(*fakeAgent, string, string, <-chan struct{}) string, cfg ProxyConfig) (*editor, *fakeAgent) {
	t.Helper()
	agentR, agentW, a := startAgent(t, onPrompt)
	clientR, proxyOut := io.Pipe()
	proxyIn, clientW := io.Pipe()
	t.Cleanup(func() { proxyOut.Close(); clientW.Close() })
	if cfg.Policy == (relay.Policy{}) {
		cfg.Policy = relay.DefaultPolicy()
	}
	if cfg.Brakes == (relay.Brakes{}) {
		cfg.Brakes = relay.DefaultBrakes()
	}
	cfg.Runtime = "fake"
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = NewProxy(proxyIn, proxyOut, agentR, agentW, cfg).Run(ctx) }()
	e := &editor{pick: "yes"}
	e.conn = jsonrpc.New(clientR, clientW, jsonrpc.Options{
		Notify: func(method string, params json.RawMessage) {
			var p struct{ SessionID string }
			_ = json.Unmarshal(params, &p)
			e.mu.Lock()
			if method == "_aval/relay" {
				e.relays = append(e.relays, params)
			} else {
				e.seen = append(e.seen, p.SessionID)
				e.notes = append(e.notes, params)
			}
			e.mu.Unlock()
		},
		Request: func(method string, params json.RawMessage) (any, error) {
			e.mu.Lock()
			e.asks = append(e.asks, params)
			e.mu.Unlock()
			return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": e.pick}}, nil
		},
	})
	return e, a
}

func (e *editor) call(t *testing.T, method string, params, out any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := e.conn.Call(ctx, method, params, out); err != nil {
		t.Fatalf("%s: %v", method, err)
	}
}

func (e *editor) prompt(t *testing.T, session, text string) string {
	t.Helper()
	var res struct{ StopReason string }
	e.call(t, "session/prompt", map[string]any{"sessionId": session, "prompt": []map[string]string{{"type": "text", "text": text}}}, &res)
	return res.StopReason
}

func (e *editor) open(t *testing.T) string {
	t.Helper()
	e.call(t, "initialize", map[string]any{"protocolVersion": 1}, &struct{}{})
	var res struct{ SessionID string }
	e.call(t, "session/new", map[string]any{"cwd": "/work", "mcpServers": []any{}}, &res)
	return res.SessionID
}

// fillsOnce fills the first session's context; the second one answers.
func fillsOnce(a *fakeAgent, s, _ string, _ <-chan struct{}) string {
	if s == "s1" {
		a.usage(s, 20_000)
		a.usage(s, 250_000)
	} else {
		a.usage(s, 1_000)
	}
	return "end_turn"
}

func TestProxy_StableClientSessionID(t *testing.T) {
	e, a := startProxy(t, fillsOnce, ProxyConfig{})
	id := e.open(t)
	e.prompt(t, id, "migrate the parser")
	if got := e.prompt(t, id, "and the lexer"); got != "end_turn" {
		t.Fatalf("stop reason = %q", got)
	}
	calls := strings.Join(a.callLog(), "|")
	if !strings.Contains(calls, "session/new|session/prompt s1|session/new|session/close s1|session/prompt s2") {
		t.Fatalf("agent calls = %s, want a new session before the second turn, the old one closed", calls)
	}
	second := a.prompts["s2"][0]
	if !strings.Contains(second, relay.CapsuleHeader) || !strings.Contains(second, "migrate the parser") || !strings.HasSuffix(strings.TrimSpace(second), "and the lexer") {
		t.Fatalf("first prompt of s2 = %q, want the capsule, then the person's request", second)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, s := range e.seen {
		if s != id {
			t.Fatalf("the editor saw session id %q among updates %q, want only %q", s, e.seen, id)
		}
	}
	if len(e.seen) != 3 {
		t.Fatalf("the editor saw %d updates, want the 3 the agent sent", len(e.seen))
	}
}

func TestProxy_NoticesTheRelay(t *testing.T) {
	e, _ := startProxy(t, fillsOnce, ProxyConfig{})
	id := e.open(t)
	e.prompt(t, id, "migrate the parser")
	e.prompt(t, id, "and the lexer")
	e.prompt(t, id, "and the tests")
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.relays) != 1 {
		t.Fatalf("the editor got %d _aval/relay notices, want 1: %s", len(e.relays), e.relays)
	}
	var got struct {
		SessionID, From, To string
		Tokens              int
	}
	if err := json.Unmarshal(e.relays[0], &got); err != nil {
		t.Fatal(err)
	}
	if got.SessionID != id || got.From != "s1" || got.To != "s2" || got.Tokens != 250_000 {
		t.Fatalf("_aval/relay = %+v, want sessionId %s, from s1, to s2, tokens 250000", got, id)
	}
	if last := e.seen[len(e.seen)-1]; last != id {
		t.Fatalf("the update after the relay carries %q, want %q", last, id)
	}
}

func TestProxy_ForwardsPermissionRequests(t *testing.T) {
	e, a := startProxy(t, func(a *fakeAgent, s, _ string, _ <-chan struct{}) string {
		var out json.RawMessage
		err := a.conn.Call(context.Background(), "session/request_permission", map[string]any{
			"sessionId": s, "toolCall": map[string]any{"toolCallId": "t1"},
			"options": []map[string]string{{"optionId": "no", "kind": "reject_once"}, {"optionId": "yes", "kind": "allow_once"}},
		}, &out)
		if err != nil {
			t.Errorf("request_permission: %v", err)
		}
		a.perm <- out
		return "end_turn"
	}, ProxyConfig{})
	e.pick = "no"
	id := e.open(t)
	e.prompt(t, id, "go")
	if got := string(<-a.perm); got != `{"outcome":{"optionId":"no","outcome":"selected"}}` {
		t.Fatalf("the agent got %s, want the editor's own answer untouched", got)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.asks) != 1 || !strings.Contains(string(e.asks[0]), `"toolCallId":"t1"`) || !strings.Contains(string(e.asks[0]), `"sessionId":"`+id+`"`) {
		t.Fatalf("the editor was asked %s, want the request with its own session id", e.asks)
	}
}

// BenchmarkProxy measures one editor request answered by the agent through the
// proxy (A-budget: under 5 ms added per message); compare ns/op with
// BenchmarkDirect, the same exchange without it.
func BenchmarkProxy(b *testing.B) {
	benchPing(b, true)
}

func BenchmarkDirect(b *testing.B) {
	benchPing(b, false)
}

func benchPing(b *testing.B, viaProxy bool) {
	fromAgent, agentOut := io.Pipe()
	agentIn, toAgent := io.Pipe()
	agent := jsonrpc.New(agentIn, agentOut, jsonrpc.Options{Request: func(string, json.RawMessage) (any, error) {
		return map[string]any{"ok": true}, nil
	}})
	_ = agent
	var client *jsonrpc.Conn
	if viaProxy {
		clientR, proxyOut := io.Pipe()
		proxyIn, clientW := io.Pipe()
		cfg := ProxyConfig{Runtime: "fake", Policy: relay.DefaultPolicy(), Brakes: relay.DefaultBrakes()}
		go func() { _ = NewProxy(proxyIn, proxyOut, fromAgent, toAgent, cfg).Run(context.Background()) }()
		client = jsonrpc.New(clientR, clientW, jsonrpc.Options{})
	} else {
		client = jsonrpc.New(fromAgent, toAgent, jsonrpc.Options{})
	}
	ctx := context.Background()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var out json.RawMessage
		if err := client.Call(ctx, "ping", map[string]any{"i": i}, &out); err != nil {
			b.Fatal(err)
		}
	}
}
