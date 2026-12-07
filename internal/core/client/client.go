// Package client talks to aval core over its socket: it dials, says hello with
// the protocol version and calls methods, one at a time.
package client

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// Conn is one connection to the core. It is not safe for concurrent use.
type Conn struct {
	c    net.Conn
	r    *bufio.Scanner
	next uint64
}

// Dial connects to the socket at path and shakes hands. A core that speaks
// another protocol version returns an error matching api.ErrVersion.
func Dial(path string) (*Conn, error) {
	c, err := net.Dial("unix", path)
	if err != nil {
		return nil, err
	}
	r := bufio.NewScanner(c)
	r.Buffer(nil, api.MaxLine)
	conn := &Conn{c: c, r: r}
	if err := conn.Call("hello", api.Hello{Version: api.Version}, nil); err != nil {
		c.Close()
		return nil, err
	}
	return conn, nil
}

// Close closes the connection.
func (c *Conn) Close() error { return c.c.Close() }

// Call sends method with params and decodes the result into result (nil
// skips it). A failed request returns its *api.Error.
func (c *Conn) Call(method string, params, result any) error {
	c.next++
	req := api.Request{ID: c.next, Method: method}
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		req.Params = b
	}
	b, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if _, err := c.c.Write(append(b, '\n')); err != nil {
		return err
	}
	for c.r.Scan() {
		var resp api.Response
		if err := json.Unmarshal(c.r.Bytes(), &resp); err != nil {
			return err
		}
		if resp.Error != nil && (resp.ID == req.ID || resp.ID == 0) {
			return resp.Error // id 0: refused before any request was read
		}
		if resp.ID != req.ID {
			continue // an event
		}
		if result == nil {
			return nil
		}
		return json.Unmarshal(resp.Result, result)
	}
	if err := c.r.Err(); err != nil {
		return err
	}
	return fmt.Errorf("aval core: connection closed during %s", method)
}

// Subscribe asks for the events of terminals, of every terminal when none is
// named. Read them with Next and make no other call on c.
func (c *Conn) Subscribe(terminals ...string) error {
	return c.Call("subscribe", api.SubscribeParams{Terminals: terminals}, nil)
}

// SubscribeReplay is Subscribe with a lossless stream: each terminal's recent
// bytes first, every output numbered, and a terminal.resync instead of a
// terminal.gap when this client falls behind.
func (c *Conn) SubscribeReplay(terminals ...string) error {
	return c.Call("subscribe", api.SubscribeParams{Terminals: terminals, Replay: true}, nil)
}

// Next blocks for the next event of a subscription.
func (c *Conn) Next() (api.Event, error) {
	var e api.Event
	if !c.r.Scan() {
		if err := c.r.Err(); err != nil {
			return e, err
		}
		return e, io.EOF
	}
	err := json.Unmarshal(c.r.Bytes(), &e)
	return e, err
}
