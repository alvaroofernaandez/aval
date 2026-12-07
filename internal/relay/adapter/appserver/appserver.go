// Package appserver is a client of the Codex app-server (`codex app-server`),
// the relay's route for Codex: it injects the capsule into a thread as
// Responses API items and asks Codex to compact the thread. The field names
// are those of `codex app-server generate-json-schema` (codex-cli 0.155.1).
package appserver

import (
	"context"
	"encoding/json"
	"io"
	"sync"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/jsonrpc"
)

// exactErrPct is the bound of a reading the server reports itself.
const exactErrPct = 0.02

type usage struct {
	tokens, window, floor int
}

// Client talks to one app-server.
type Client struct {
	conn *jsonrpc.Conn
	mu   sync.Mutex
	use  map[string]usage // by thread id
}

// New reads the server's messages from r and writes requests to w. The
// app-server's JSON-RPC leaves out the "jsonrpc" member.
func New(r io.Reader, w io.Writer) *Client {
	c := &Client{use: map[string]usage{}}
	c.conn = jsonrpc.New(r, w, jsonrpc.Options{OmitVersion: true, Notify: c.notify})
	return c
}

// notify keeps the token usage of each thread.
func (c *Client) notify(method string, params json.RawMessage) {
	if method != "thread/tokenUsage/updated" {
		return
	}
	var p struct {
		ThreadID   string `json:"threadId"`
		TokenUsage struct {
			Total struct {
				TotalTokens int `json:"totalTokens"`
			} `json:"total"`
			ModelContextWindow int `json:"modelContextWindow"`
		} `json:"tokenUsage"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	u := c.use[p.ThreadID]
	if u.tokens == 0 {
		u.floor = p.TokenUsage.Total.TotalTokens
	}
	u.tokens, u.window = p.TokenUsage.Total.TotalTokens, p.TokenUsage.ModelContextWindow
	c.use[p.ThreadID] = u
}

// Initialize performs the handshake: initialize, then the initialized
// notification.
func (c *Client) Initialize(ctx context.Context) error {
	err := c.conn.Call(ctx, "initialize", map[string]any{
		"clientInfo": map[string]string{"name": "aval", "version": "0"},
	}, nil)
	if err != nil {
		return err
	}
	return c.conn.Notify("initialized", nil)
}

// StartThread opens a thread in cwd and returns its id.
func (c *Client) StartThread(ctx context.Context, cwd string) (string, error) {
	var res struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	err := c.conn.Call(ctx, "thread/start", map[string]string{"cwd": cwd}, &res)
	return res.Thread.ID, err
}

// InjectItems adds raw Responses API items to the thread's history.
func (c *Client) InjectItems(ctx context.Context, thread string, items []json.RawMessage) error {
	return c.conn.Call(ctx, "thread/inject_items", map[string]any{"threadId": thread, "items": items}, nil)
}

// Compact asks Codex to compact the thread.
func (c *Client) Compact(ctx context.Context, thread string) error {
	return c.conn.Call(ctx, "thread/compact/start", map[string]string{"threadId": thread}, nil)
}

// Reading is the thread's context measure from its token usage updates; the
// zero Reading until one arrives.
func (c *Client) Reading(thread string) relay.Reading {
	c.mu.Lock()
	defer c.mu.Unlock()
	u, ok := c.use[thread]
	if !ok {
		return relay.Reading{}
	}
	return relay.Reading{Tokens: u.tokens, Window: u.window, ErrPct: exactErrPct, FloorTokens: u.floor, Source: relay.SourceExact}
}
