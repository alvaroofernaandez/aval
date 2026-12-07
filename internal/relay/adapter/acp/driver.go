package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/jsonrpc"
)

// Errors of a run.
var (
	// ErrTurnStuck: the agent did not end a cancelled turn in time, so no new
	// session was started: the old one is never left running a turn (A7).
	ErrTurnStuck = errors.New("acp: the cancelled turn did not end")
	// ErrStopped: the agent ended a turn for a reason other than end_turn.
	ErrStopped = errors.New("acp: the agent stopped the turn")
	// ErrProtocol: the agent speaks another ACP version.
	ErrProtocol = errors.New("acp: unsupported protocol version")
)

// MCPServer is a stdio MCP server handed to every session.
type MCPServer struct {
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Env     []EnvVar `json:"env"`
}

// EnvVar is one environment variable of an MCPServer.
type EnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Config is what a Driver needs.
type Config struct {
	Runtime       string // the agent's name; it keys the chain
	Cwd           string
	MCP           []MCPServer
	Policy        relay.Policy
	Brakes        relay.Brakes
	Facts         func() relay.Capsule // repository facts; nil for none
	Work          func() []string      // running work, one line each; nil for none
	Approve       bool                 // allow permission requests once; otherwise reject
	CancelTimeout time.Duration        // how long a cancelled turn may take; 0 is 30s
	OnLink        func(chainKey string, l relay.Link)
	Log           io.Writer // human lines about each relay; nil for none
}

// Driver runs one task against an agent over ACP, relaying at the threshold.
type Driver struct {
	cfg  Config
	conn *jsonrpc.Conn

	mu         sync.Mutex // guards everything below, which the read loop also touches
	track      *tracker
	chain      relay.Chain
	sid        string // the session the agent is working in
	key        string // the chain key: runtime and first session
	turning    bool   // a session/prompt is in flight
	cancelling bool   // the driver asked for the turn to end
	lastBrake  relay.BrakeReason
	relayC     chan struct{} // the threshold was crossed mid-turn
}

// NewDriver reads the agent's messages from r and writes its own to w.
func NewDriver(r io.Reader, w io.Writer, cfg Config) *Driver {
	d := &Driver{cfg: cfg, track: newTracker(cfg.Runtime), relayC: make(chan struct{}, 1)}
	if d.cfg.CancelTimeout <= 0 {
		d.cfg.CancelTimeout = 30 * time.Second
	}
	d.conn = jsonrpc.New(r, w, jsonrpc.Options{Request: d.onRequest, Notify: d.onNotify})
	return d
}

// ChainKey names the chain of a runtime's first session (A14): two runtimes
// in one repository never share one, whatever their session ids.
func ChainKey(runtime, firstSession string) string {
	safe := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.' {
				return r
			}
			return '_'
		}, s)
	}
	return "acp-" + safe(runtime) + "-" + safe(firstSession)
}

func (d *Driver) logf(format string, args ...any) {
	if d.cfg.Log != nil {
		fmt.Fprintf(d.cfg.Log, "relay: "+format+"\n", args...)
	}
}

// onRequest answers what the agent asks of its client. The driver declares no
// fs or terminal capability, so only permission requests arrive: they are
// rejected unless the run was started with Approve.
func (d *Driver) onRequest(method string, params json.RawMessage) (any, error) {
	if method != "session/request_permission" {
		return nil, jsonrpc.ErrMethodNotFound
	}
	var p struct {
		Options []struct {
			OptionID string `json:"optionId"`
			Kind     string `json:"kind"`
		} `json:"options"`
	}
	_ = json.Unmarshal(params, &p)
	kind := "reject_once"
	if d.cfg.Approve {
		kind = "allow_once"
	}
	for _, o := range p.Options {
		if o.Kind == kind {
			return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": o.OptionID}}, nil
		}
	}
	return map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}, nil
}

// onNotify feeds the tracker and, mid-turn, asks the turn to end when the
// policy says relay and no brake refuses.
func (d *Driver) onNotify(method string, params json.RawMessage) {
	if method != "session/update" {
		return
	}
	var p struct {
		SessionID string          `json:"sessionId"`
		Update    json.RawMessage `json:"update"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if p.SessionID != d.sid {
		return
	}
	d.track.observe(p.Update)
	if !d.turning || d.cancelling {
		return
	}
	if d.cfg.Policy.Decide(relay.Snapshot{Reading: d.track.reading()}).Action != relay.ActionRelay {
		return
	}
	if why := d.cfg.Brakes.Check(d.chain, relay.Attempt{Fingerprint: d.track.fingerprint(), Turn: d.track.calls}); why != relay.BrakeNone {
		if why != d.lastBrake {
			d.logf("braked: %s", why)
		}
		d.lastBrake = why
		return
	}
	d.cancelling = true
	d.relayC <- struct{}{}
}

// newSession opens a session with the aval MCP server and the others given.
func (d *Driver) newSession(ctx context.Context) (string, error) {
	servers := d.cfg.MCP
	if servers == nil {
		servers = []MCPServer{}
	}
	var res struct {
		SessionID string `json:"sessionId"`
	}
	err := d.conn.Call(ctx, "session/new", map[string]any{"cwd": d.cfg.Cwd, "mcpServers": servers}, &res)
	return res.SessionID, err
}

// turn sends one prompt and waits for its answer. When the policy asks for a
// relay it cancels the turn and waits, bounded, for the agent to end it: the
// session is never left running (A7). It reports whether it cancelled.
func (d *Driver) turn(ctx context.Context, prompt string) (stop string, cancelled bool, err error) {
	d.mu.Lock()
	sid := d.sid
	d.turning, d.cancelling = true, false
	d.track.addPrompt(prompt)
	select {
	case <-d.relayC:
	default:
	}
	d.mu.Unlock()
	type answer struct {
		stop string
		err  error
	}
	done := make(chan answer, 1)
	go func() {
		var res struct {
			StopReason string `json:"stopReason"`
		}
		err := d.conn.Call(ctx, "session/prompt", map[string]any{
			"sessionId": sid, "prompt": []map[string]string{{"type": "text", "text": prompt}},
		}, &res)
		done <- answer{res.StopReason, err}
	}()
	defer func() {
		d.mu.Lock()
		d.turning = false
		d.mu.Unlock()
	}()
	select {
	case a := <-done:
		return a.stop, false, a.err
	case <-ctx.Done():
		_ = d.conn.Notify("session/cancel", map[string]string{"sessionId": sid})
		return "", false, ctx.Err()
	case <-d.relayC:
	}
	_ = d.conn.Notify("session/cancel", map[string]string{"sessionId": sid})
	select {
	case a := <-done:
		return a.stop, a.stop == "cancelled", a.err
	case <-time.After(d.cfg.CancelTimeout):
		return "", false, ErrTurnStuck
	case <-ctx.Done():
		return "", false, ctx.Err()
	}
}

// Run sends the task and keeps the agent working through relays until it
// ends a turn on its own.
func (d *Driver) Run(ctx context.Context, task string) error {
	var init struct {
		ProtocolVersion int `json:"protocolVersion"`
	}
	if err := d.conn.Call(ctx, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}, &init); err != nil {
		return err
	}
	if init.ProtocolVersion != 1 {
		return fmt.Errorf("%w: %d", ErrProtocol, init.ProtocolVersion)
	}
	sid, err := d.newSession(ctx)
	if err != nil {
		return err
	}
	d.mu.Lock()
	d.sid, d.key = sid, ChainKey(d.cfg.Runtime, sid)
	d.mu.Unlock()
	prompt := task
	for {
		stop, cancelled, err := d.turn(ctx, prompt)
		switch {
		case err != nil:
			return err
		case cancelled:
			if prompt, err = d.swap(ctx, task); err != nil {
				return err
			}
		case stop == "end_turn":
			return nil
		default:
			return fmt.Errorf("%w: %s", ErrStopped, stop)
		}
	}
}

// swap replaces the finished session with a new one and returns the capsule
// that is its first prompt. The old session is closed right after the new
// one opens: the capsule prompt blocks for a whole turn.
func (d *Driver) swap(ctx context.Context, task string) (string, error) {
	d.mu.Lock()
	tokens := d.track.reading().Tokens
	link := relay.Link{SessionID: d.sid, Fingerprint: d.track.fingerprint(), Turn: d.track.calls}
	d.chain = d.chain.Record(link)
	old, key, capsule := d.sid, d.key, d.capsule(task, tokens)
	d.mu.Unlock()
	if d.cfg.OnLink != nil {
		d.cfg.OnLink(key, link)
	}
	sid, err := d.newSession(ctx)
	if err != nil {
		return "", err
	}
	d.mu.Lock()
	d.sid = sid
	d.track.restart()
	d.mu.Unlock()
	_ = d.conn.Call(ctx, "session/close", map[string]string{"sessionId": old}, nil)
	d.logf("relayed at about %dk tokens: session %s replaced by %s", tokens/1000, old, sid)
	return capsule, nil
}

// capsule is the first prompt of the next session. The caller holds d.mu.
func (d *Driver) capsule(task string, tokens int) string {
	note := fmt.Sprintf("The previous session was relayed at about %dk tokens; its last turn was cancelled at a boundary. Continue the task from the state above.", tokens/1000)
	return capsuleText(d.cfg.Facts, d.cfg.Work, d.cfg.Policy, d.track, task, task, note)
}

// capsuleText is the capsule of the work and, verbatim, the agent's latest
// messages: what a new session starts from.
func capsuleText(facts func() relay.Capsule, work func() []string, pol relay.Policy, t *tracker, first, last, note string) string {
	var c relay.Capsule
	if facts != nil {
		c = facts()
	}
	c.FirstPrompt, c.LastPrompt, c.Note = first, last, note
	c.Files = t.files()
	if work != nil {
		c.Work = work()
	}
	text := relay.Render(c, pol.CapsuleTokens)
	if tail := t.tail(pol.TailTokens); len(tail) > 0 {
		text += "\n## Latest messages (verbatim)\n" + relay.Redact(strings.Join(tail, "\n\n")) + "\n"
	}
	return text
}
