// Package jsonrpc is the newline-delimited JSON-RPC transport the relay's
// ACP and Codex app-server clients share: id correlation, requests handled
// off the read loop, notifications in order.
package jsonrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
)

// ErrClosed is returned by a call made, or waiting, when the peer is gone.
var ErrClosed = errors.New("jsonrpc: connection closed")

// ErrMethodNotFound is what a Request handler returns for an unknown method.
var ErrMethodNotFound = errors.New("jsonrpc: method not found")

// Error is a JSON-RPC error object. A Call answered with one returns it.
type Error struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *Error) Error() string { return e.Message }

// Message is one JSON-RPC message of any kind.
type Message struct {
	JSONRPC string          `json:"jsonrpc,omitempty"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Options configures a Conn.
type Options struct {
	// Request answers a request from the peer. A nil Request, or the error
	// ErrMethodNotFound, answers "method not found". An *Error is sent as is.
	Request func(method string, params json.RawMessage) (any, error)
	// Notify receives the peer's notifications, in order, on the read loop:
	// it must not block.
	Notify func(method string, params json.RawMessage)
	// OmitVersion leaves the "jsonrpc" member out (Codex app-server does).
	OmitVersion bool
}

// Conn is one JSON-RPC connection.
type Conn struct {
	w    io.Writer
	opt  Options
	wmu  sync.Mutex // serialises writes
	mu   sync.Mutex // guards next and wait
	next int
	wait map[string]chan Message
	done chan struct{}
	busy sync.WaitGroup // requests of the peer being answered
}

// New starts reading r; messages are written to w.
func New(r io.Reader, w io.Writer, o Options) *Conn {
	c := &Conn{w: w, opt: o, wait: map[string]chan Message{}, done: make(chan struct{})}
	go c.read(r)
	return c
}

func (c *Conn) read(r io.Reader) {
	dec := json.NewDecoder(r)
	for {
		var m Message
		if err := dec.Decode(&m); err != nil {
			break
		}
		switch {
		case m.Method != "" && len(m.ID) > 0:
			c.busy.Add(1)
			go c.answer(m)
		case m.Method != "":
			if c.opt.Notify != nil {
				c.opt.Notify(m.Method, m.Params)
			}
		default:
			c.mu.Lock()
			ch := c.wait[string(m.ID)]
			delete(c.wait, string(m.ID))
			c.mu.Unlock()
			if ch != nil {
				ch <- m
			}
		}
	}
	close(c.done)
}

// answer replies to a request of the peer.
func (c *Conn) answer(m Message) {
	defer c.busy.Done()
	reply := Message{ID: m.ID}
	var res any
	err := ErrMethodNotFound
	if c.opt.Request != nil {
		res, err = c.opt.Request(m.Method, m.Params)
	}
	var je *Error
	switch {
	case errors.As(err, &je):
		reply.Error = je
	case errors.Is(err, ErrMethodNotFound):
		reply.Error = &Error{Code: -32601, Message: "method not found: " + m.Method}
	case err != nil:
		reply.Error = &Error{Code: -32603, Message: err.Error()}
	default:
		raw, merr := Marshal(res)
		if merr != nil {
			reply.Error = &Error{Code: -32603, Message: merr.Error()}
		} else {
			reply.Result = raw
		}
	}
	_ = c.write(reply) // the peer may have closed its side only: its answer still goes
}

func (c *Conn) send(m Message) error {
	select {
	case <-c.done:
		return ErrClosed
	default:
	}
	return c.write(m)
}

func (c *Conn) write(m Message) error {
	if !c.opt.OmitVersion {
		m.JSONRPC = "2.0"
	}
	raw, err := Marshal(m)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if _, err := c.w.Write(append(raw, '\n')); err != nil {
		return fmt.Errorf("%w: %v", ErrClosed, err)
	}
	return nil
}

func marshalParams(params any) (json.RawMessage, error) {
	if params == nil {
		return nil, nil
	}
	return Marshal(params)
}

// Marshal is json.Marshal without HTML escaping, so a forwarded message keeps
// its bytes.
func Marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// Call sends a request and decodes the result into result (nil to ignore).
func (c *Conn) Call(ctx context.Context, method string, params, result any) error {
	raw, err := marshalParams(params)
	if err != nil {
		return err
	}
	ch := make(chan Message, 1)
	c.mu.Lock()
	c.next++
	id := strconv.Itoa(c.next)
	c.wait[id] = ch
	c.mu.Unlock()
	forget := func() {
		c.mu.Lock()
		delete(c.wait, id)
		c.mu.Unlock()
	}
	if err := c.send(Message{ID: json.RawMessage(id), Method: method, Params: raw}); err != nil {
		forget()
		return err
	}
	var m Message
	select {
	case m = <-ch:
	case <-c.done:
		select { // an answer that arrived just before the stream ended still counts
		case m = <-ch:
		default:
			return ErrClosed
		}
	case <-ctx.Done():
		forget()
		return ctx.Err()
	}
	if m.Error != nil {
		return m.Error
	}
	if result != nil && len(m.Result) > 0 {
		return json.Unmarshal(m.Result, result)
	}
	return nil
}

// Notify sends a notification.
func (c *Conn) Notify(method string, params any) error {
	raw, err := marshalParams(params)
	if err != nil {
		return err
	}
	return c.send(Message{Method: method, Params: raw})
}

// Done is closed when the peer's stream ends.
func (c *Conn) Done() <-chan struct{} { return c.done }

// Drain waits for the stream to end and for every request it carried to be
// answered: what a peer that sends its requests and closes still gets back.
func (c *Conn) Drain() {
	<-c.done
	c.busy.Wait()
}
