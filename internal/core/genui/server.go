package genui

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

// ToolName is the one tool the server lists.
const ToolName = "aval_ui"

// waitMS is how long a call waits for the person: ten minutes.
const waitMS = 10 * 60 * 1000

// fallbackVersion is the MCP version answered to a client that names none.
const fallbackVersion = "2025-03-26"

type rpcRequest struct {
	ID     json.RawMessage `json:"id"` // absent on a notification
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve runs the MCP server (JSON-RPC lines over stdio) on in and out until
// in ends. Each tool call dials the core at socket, shows the panel and
// blocks until the person answers; requests are served one at a time.
func Serve(in io.Reader, out io.Writer, socket string) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(nil, api.MaxLine)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		var req rpcRequest
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			if err := enc.Encode(reply(nil, nil, &rpcError{-32700, err.Error()})); err != nil {
				return err
			}
			continue
		}
		result, rerr := handle(req, socket)
		if req.ID == nil { // a notification gets no answer
			continue
		}
		if err := enc.Encode(reply(req.ID, result, rerr)); err != nil {
			return err
		}
	}
	return sc.Err()
}

func reply(id json.RawMessage, result any, e *rpcError) map[string]any {
	m := map[string]any{"jsonrpc": "2.0", "id": id}
	if e != nil {
		m["error"] = e
	} else {
		m["result"] = result
	}
	return m
}

func handle(req rpcRequest, socket string) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = fallbackVersion
		}
		return map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "aval-ui", "version": fmt.Sprint(api.Version)},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": []any{map[string]any{
			"name":        ToolName,
			"description": "Show the person a panel in aval desktop (review, checklist, kanban, form or table) and wait for their answer.",
			"inputSchema": schema(),
		}}}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Name != ToolName {
			return nil, &rpcError{-32602, "the only tool is " + ToolName}
		}
		text, err := show(socket, p.Arguments)
		if err != nil {
			return toolResult(err.Error(), true), nil
		}
		return toolResult(text, false), nil
	}
	return nil, &rpcError{-32601, "method not found: " + req.Method}
}

func toolResult(text string, isError bool) map[string]any {
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": isError}
}

// show validates the call, shows the panel through the core and returns the
// person's answer as the JSON the agent reads.
func show(socket string, arguments json.RawMessage) (string, error) {
	var a api.ShowParams
	if err := json.Unmarshal(arguments, &a); err != nil {
		return "", fmt.Errorf("the arguments are a JSON object with kind and payload: %w", err)
	}
	if err := Validate(a.Kind, a.Payload); err != nil {
		return "", err
	}
	a.Terminal = os.Getenv("AVAL_TERMINAL") // the core terminal the agent runs in
	conn, err := client.Dial(socket)
	if err != nil {
		return "", fmt.Errorf("aval core is not reachable (start it with aval ctl serve): %w", err)
	}
	defer conn.Close()
	var shown api.ShowResult
	if err := conn.Call("ui.show", a, &shown); err != nil {
		return "", coreError(err)
	}
	var w api.UIWaitResult
	if err := conn.Call("ui.wait", api.UIWaitParams{ID: shown.ID, Rev: shown.Rev, TimeoutMS: waitMS}, &w); err != nil {
		return "", coreError(err)
	}
	b, err := json.Marshal(map[string]any{"id": shown.ID, "rev": shown.Rev, "answer": w.Answer})
	return string(b), err
}

// coreError says what an agent should do about a failed core call.
func coreError(err error) error {
	switch {
	case errors.Is(err, api.ErrStale):
		return fmt.Errorf("stale: the panel changed before it was answered; show it again: %w", err)
	case errors.Is(err, api.ErrTimeout):
		return fmt.Errorf("the person did not answer in time: %w", err)
	case errors.Is(err, api.ErrNotFound):
		return fmt.Errorf("there is no panel with that id; leave id out to show a new one: %w", err)
	}
	return err
}
