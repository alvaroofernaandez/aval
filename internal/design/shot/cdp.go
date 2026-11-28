package shot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ErrProtocol is an error the browser answered a command with.
var ErrProtocol = errors.New("devtools protocol error")

// client is a DevTools protocol session over one WebSocket. Commands run one
// at a time, which is all a screenshot run needs.
type client struct {
	ws   *conn
	next int
}

func newClient(ws *conn) *client { return &client{ws: ws} }

type response struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// call sends one command and returns its result. Events and answers to other
// ids are skipped. When ctx ends the read is interrupted and the connection is
// left unusable.
func (c *client) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.next++
	id := c.next
	req, err := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = c.ws.c.SetReadDeadline(time.Unix(1, 0)) })
	defer stop()
	if err := c.ws.writeText(req); err != nil {
		return nil, err
	}
	for {
		msg, err := c.ws.readText()
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("%s: %w", method, err)
		}
		var r response
		if json.Unmarshal(msg, &r) != nil || r.ID != id {
			continue
		}
		if r.Error != nil {
			return nil, fmt.Errorf("%s: %w: %s (%d)", method, ErrProtocol, r.Error.Message, r.Error.Code)
		}
		return r.Result, nil
	}
}
