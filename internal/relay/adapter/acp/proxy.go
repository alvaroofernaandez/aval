package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/jsonrpc"
)

// ProxyConfig is what a Proxy needs.
type ProxyConfig struct {
	Runtime string
	Policy  relay.Policy
	Brakes  relay.Brakes
	Facts   func() relay.Capsule // repository facts; nil for none
	Work    func() []string      // running work, one line each; nil for none
	OnLink  func(chainKey string, l relay.Link)
	Log     io.Writer // human lines about each relay; nil for none
}

// Proxy sits between an editor and an agent. The editor keeps one session id
// for as long as the proxy runs; behind it the agent's session is replaced at
// a turn boundary when the context is full. Everything else, permission
// requests included, is forwarded as is, with the session id rewritten.
type Proxy struct {
	cfg           ProxyConfig
	client, agent *jsonrpc.Conn
	ready         chan struct{} // closed once both connections exist

	mu       sync.Mutex // guards everything below
	clientID string     // the id the editor knows: the first session's
	agentID  string     // the id the agent's current session has
	newArgs  json.RawMessage
	track    *tracker
	chain    relay.Chain
	first    string // the first request of the work
	last     string // the latest one
	due      bool   // a relay is due before the next turn
}

// NewProxy reads the editor from clientR and answers on clientW; it talks to
// the agent over agentW and agentR.
func NewProxy(clientR io.Reader, clientW io.Writer, agentR io.Reader, agentW io.Writer, cfg ProxyConfig) *Proxy {
	p := &Proxy{cfg: cfg, ready: make(chan struct{}), track: newTracker(cfg.Runtime)}
	p.client = jsonrpc.New(clientR, clientW, jsonrpc.Options{Request: p.fromClient, Notify: p.clientNotice})
	p.agent = jsonrpc.New(agentR, agentW, jsonrpc.Options{Request: p.fromAgent, Notify: p.agentNotice})
	close(p.ready)
	return p
}

// Run forwards until either side ends or ctx is cancelled.
func (p *Proxy) Run(ctx context.Context) error {
	clientGone := make(chan struct{})
	go func() { p.client.Drain(); close(clientGone) }()
	select {
	case <-clientGone:
	case <-p.agent.Done():
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

// rewrite sets the sessionId member of params to to when it is from.
func rewrite(params json.RawMessage, from, to string) json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(params, &m) != nil {
		return params
	}
	var id string
	if json.Unmarshal(m["sessionId"], &id) != nil || id != from {
		return params
	}
	m["sessionId"], _ = json.Marshal(to)
	out, err := jsonrpc.Marshal(m)
	if err != nil {
		return params
	}
	return out
}

// toAgent and toClient name the two directions of the rewrite.
func (p *Proxy) toAgent(params json.RawMessage) json.RawMessage {
	p.mu.Lock()
	defer p.mu.Unlock()
	return rewrite(params, p.clientID, p.agentID)
}

func (p *Proxy) toClient(params json.RawMessage) json.RawMessage {
	p.mu.Lock()
	defer p.mu.Unlock()
	return rewrite(params, p.agentID, p.clientID)
}

// forward calls method on conn and hands the answer back untouched; an error
// answer travels as the *jsonrpc.Error it is.
func forward(conn *jsonrpc.Conn, method string, params json.RawMessage) (any, error) {
	var res json.RawMessage
	if err := conn.Call(context.Background(), method, params, &res); err != nil {
		return nil, err
	}
	if len(res) == 0 {
		return map[string]any{}, nil
	}
	return res, nil
}

func (p *Proxy) fromClient(method string, params json.RawMessage) (any, error) {
	<-p.ready
	switch method {
	case "session/new":
		return p.newSession(params)
	case "session/prompt":
		return p.prompt(params)
	}
	return forward(p.agent, method, p.toAgent(params))
}

func (p *Proxy) clientNotice(method string, params json.RawMessage) {
	<-p.ready
	_ = p.agent.Notify(method, p.toAgent(params))
}

func (p *Proxy) fromAgent(method string, params json.RawMessage) (any, error) {
	<-p.ready
	return forward(p.client, method, p.toClient(params))
}

func (p *Proxy) agentNotice(method string, params json.RawMessage) {
	<-p.ready
	if method == "session/update" {
		var u struct {
			SessionID string          `json:"sessionId"`
			Update    json.RawMessage `json:"update"`
		}
		p.mu.Lock()
		if json.Unmarshal(params, &u) == nil && u.SessionID == p.agentID {
			p.track.observe(u.Update)
		}
		p.mu.Unlock()
	}
	_ = p.client.Notify(method, p.toClient(params))
}

// newSession opens the editor's session. The first one gives the editor its
// stable id; any later session passes through unrelayed.
func (p *Proxy) newSession(params json.RawMessage) (any, error) {
	res, err := forward(p.agent, "session/new", params)
	if err != nil {
		return nil, err
	}
	got := sessionOf(res)
	p.mu.Lock()
	if p.clientID == "" {
		p.clientID, p.agentID, p.newArgs = got, got, params
	}
	p.mu.Unlock()
	return res, nil
}

// prompt forwards a turn. When the last one left the context past the
// threshold, the agent's session is replaced first and the capsule leads the
// person's request: never mid-turn (A7).
func (p *Proxy) prompt(params json.RawMessage) (any, error) {
	var req struct {
		SessionID string            `json:"sessionId"`
		Prompt    []json.RawMessage `json:"prompt"`
	}
	_ = json.Unmarshal(params, &req)
	p.mu.Lock()
	tracked := req.SessionID == p.clientID
	if tracked {
		p.last = promptText(req.Prompt)
		if p.first == "" {
			p.first = p.last
		}
		p.track.addPrompt(p.last)
	}
	due := tracked && p.due
	p.mu.Unlock()
	if due {
		var err error
		if params, err = p.swap(req.Prompt, params); err != nil {
			return nil, err
		}
	}
	res, err := forward(p.agent, "session/prompt", p.toAgent(params))
	if tracked {
		p.judge()
	}
	return res, err
}

// promptText is the text blocks of a prompt, joined.
func promptText(blocks []json.RawMessage) string {
	var parts []string
	for _, b := range blocks {
		var c struct{ Type, Text string }
		if json.Unmarshal(b, &c) == nil && c.Type == "text" {
			parts = append(parts, c.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// judge decides, at the end of a turn, whether the next one starts a new
// session.
func (p *Proxy) judge() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.due = false
	if p.cfg.Policy.Decide(relay.Snapshot{Reading: p.track.reading()}).Action != relay.ActionRelay {
		return
	}
	if why := p.cfg.Brakes.Check(p.chain, relay.Attempt{Fingerprint: p.track.fingerprint(), Turn: p.track.calls}); why != relay.BrakeNone {
		p.logf("braked: %s", why)
		return
	}
	p.due = true
}

func (p *Proxy) logf(format string, args ...any) {
	if p.cfg.Log != nil {
		fmt.Fprintf(p.cfg.Log, "relay: "+format+"\n", args...)
	}
}

// swap replaces the agent's session and returns the prompt params for the
// new one: the capsule first, then the person's blocks.
func (p *Proxy) swap(blocks []json.RawMessage, params json.RawMessage) (json.RawMessage, error) {
	p.mu.Lock()
	tokens := p.track.reading().Tokens
	link := relay.Link{SessionID: p.agentID, Fingerprint: p.track.fingerprint(), Turn: p.track.calls}
	p.chain = p.chain.Record(link)
	old, client, key, args := p.agentID, p.clientID, ChainKey(p.cfg.Runtime, p.clientID), p.newArgs
	note := fmt.Sprintf("The previous session was relayed at about %dk tokens between two turns. Continue from the state above.", tokens/1000)
	text := capsuleText(p.cfg.Facts, p.cfg.Work, p.cfg.Policy, p.track, p.first, p.last, note)
	p.mu.Unlock()
	if p.cfg.OnLink != nil {
		p.cfg.OnLink(key, link)
	}
	res, err := forward(p.agent, "session/new", args)
	if err != nil {
		return nil, err
	}
	got := sessionOf(res)
	p.mu.Lock()
	p.agentID, p.due = got, false
	p.track.restart()
	p.mu.Unlock()
	_, _ = forward(p.agent, "session/close", mustJSON(map[string]string{"sessionId": old}))
	p.logf("relayed at about %dk tokens: session %s replaced by %s", tokens/1000, old, got)
	// ACP reserves names starting with _ for extensions; a client may ignore it.
	_ = p.client.Notify("_aval/relay", map[string]any{"sessionId": client, "from": old, "to": got, "tokens": tokens})
	lead, _ := jsonrpc.Marshal(map[string]string{"type": "text", "text": text + "\n## Request\n"})
	m := map[string]json.RawMessage{}
	_ = json.Unmarshal(params, &m)
	m["prompt"], _ = jsonrpc.Marshal(append([]json.RawMessage{lead}, blocks...))
	return jsonrpc.Marshal(m)
}

// sessionOf is the sessionId of a session/new answer.
func sessionOf(res any) string {
	raw, _ := res.(json.RawMessage)
	var got struct {
		SessionID string `json:"sessionId"`
	}
	_ = json.Unmarshal(raw, &got)
	return got.SessionID
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
