package acp

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay/adapter/jsonrpc"
)

// fakeAgent is an ACP agent written in Go. onPrompt plays one turn: it may
// stream updates and returns the stop reason.
type fakeAgent struct {
	t        *testing.T
	conn     *jsonrpc.Conn
	onPrompt func(a *fakeAgent, session, text string, cancelled <-chan struct{}) string

	mu       sync.Mutex
	calls    []string            // "method" or "method session", in arrival order
	prompts  map[string][]string // session -> prompt texts
	inFlight map[string]bool
	cancel   map[string]chan struct{}
	overlap  bool // a session/new arrived while a turn was running
	sessions int
	perm     chan json.RawMessage // outcomes of permission requests the agent made
}

// startAgent returns the streams a Driver (or proxy) reads from and writes to.
func startAgent(t *testing.T, onPrompt func(a *fakeAgent, session, text string, cancelled <-chan struct{}) string) (io.Reader, io.Writer, *fakeAgent) {
	t.Helper()
	fromAgent, agentOut := io.Pipe()
	agentIn, toAgent := io.Pipe()
	t.Cleanup(func() { agentOut.Close(); toAgent.Close() })
	a := &fakeAgent{t: t, onPrompt: onPrompt, prompts: map[string][]string{}, inFlight: map[string]bool{},
		cancel: map[string]chan struct{}{}, perm: make(chan json.RawMessage, 4)}
	a.conn = jsonrpc.New(agentIn, agentOut, jsonrpc.Options{Request: a.request, Notify: a.notify})
	return fromAgent, toAgent, a
}

func (a *fakeAgent) log(s string) {
	a.mu.Lock()
	a.calls = append(a.calls, s)
	a.mu.Unlock()
}

func (a *fakeAgent) cancelCh(session string) chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel[session] == nil {
		a.cancel[session] = make(chan struct{})
	}
	return a.cancel[session]
}

func (a *fakeAgent) notify(method string, params json.RawMessage) {
	var p struct{ SessionID string }
	_ = json.Unmarshal(params, &p)
	a.log(method + " " + p.SessionID)
	if method == "session/cancel" {
		close(a.cancelCh(p.SessionID))
	}
}

func (a *fakeAgent) request(method string, params json.RawMessage) (any, error) {
	var p struct {
		SessionID string
		Prompt    []struct{ Text string }
	}
	_ = json.Unmarshal(params, &p)
	switch method {
	case "initialize":
		a.log(method)
		return map[string]any{"protocolVersion": 1}, nil
	case "session/new":
		a.log(method)
		a.mu.Lock()
		defer a.mu.Unlock()
		a.overlap = a.overlap || len(a.inFlight) > 0
		a.sessions++
		return map[string]any{"sessionId": fmt.Sprintf("s%d", a.sessions)}, nil
	case "session/close":
		a.log(method + " " + p.SessionID)
		return map[string]any{}, nil
	case "session/prompt":
		a.log(method + " " + p.SessionID)
		var text strings.Builder
		for _, c := range p.Prompt {
			text.WriteString(c.Text)
		}
		a.mu.Lock()
		a.prompts[p.SessionID] = append(a.prompts[p.SessionID], text.String())
		a.inFlight[p.SessionID] = true
		a.mu.Unlock()
		stop := a.onPrompt(a, p.SessionID, text.String(), a.cancelCh(p.SessionID))
		a.mu.Lock()
		delete(a.inFlight, p.SessionID)
		a.mu.Unlock()
		return map[string]any{"stopReason": stop}, nil
	}
	return nil, jsonrpc.ErrMethodNotFound
}

// update streams one session/update to the client.
func (a *fakeAgent) update(session string, u map[string]any) {
	_ = a.conn.Notify("session/update", map[string]any{"sessionId": session, "update": u})
}

func (a *fakeAgent) usage(session string, used int) {
	a.update(session, map[string]any{"sessionUpdate": "usage_update", "used": used, "size": 1_000_000})
}

func (a *fakeAgent) text(session, s string) {
	a.update(session, map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": s}})
}

func (a *fakeAgent) callLog() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.calls...)
}
