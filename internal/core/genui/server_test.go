//go:build unix

package genui_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/genui"
)

// core runs a server in a fresh dir and returns its socket, relative to it:
// macOS caps a socket path at 104 bytes.
func core(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	s, err := api.Listen(api.Options{StateDir: "state", Socket: "core.sock"})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve() }()
	t.Cleanup(func() {
		if err := errors.Join(s.Close(), <-done); err != nil {
			t.Error(err)
		}
	})
	return "core.sock"
}

// agent is an MCP client on a stdio pipe to genui.Serve.
type agent struct {
	t    *testing.T
	in   io.WriteCloser
	out  *bufio.Scanner
	id   int
	done chan error
}

func newAgent(t *testing.T, sock string) *agent {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	a := &agent{t: t, in: inW, out: bufio.NewScanner(outR), done: make(chan error, 1)}
	go func() { a.done <- genui.Serve(inR, outW, sock); outW.Close() }()
	t.Cleanup(func() {
		inW.Close()
		if err := <-a.done; err != nil {
			t.Error(err)
		}
	})
	return a
}

// send writes a request and returns its id.
func (a *agent) send(method string, params any) int {
	a.t.Helper()
	a.id++
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": a.id, "method": method, "params": params})
	if _, err := a.in.Write(append(b, '\n')); err != nil {
		a.t.Fatal(err)
	}
	return a.id
}

type rpcResp struct {
	Result json.RawMessage `json:"result"`
}

func (a *agent) recv() rpcResp {
	a.t.Helper()
	if !a.out.Scan() {
		a.t.Fatalf("the server closed without answering: %v", a.out.Err())
	}
	var r rpcResp
	if err := json.Unmarshal(a.out.Bytes(), &r); err != nil {
		a.t.Fatal(err)
	}
	return r
}

type toolResult struct {
	IsError bool `json:"isError"`
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
}

func (r toolResult) text() string { return r.Content[0].Text }

func (a *agent) call(args map[string]any) toolResult {
	a.t.Helper()
	a.send("tools/call", map[string]any{"name": "aval_ui", "arguments": args})
	return a.result(a.recv())
}

func (a *agent) result(r rpcResp) toolResult {
	a.t.Helper()
	var tr toolResult
	if err := json.Unmarshal(r.Result, &tr); err != nil || len(tr.Content) == 0 {
		a.t.Fatalf("tools/call result %s: %v", r.Result, err)
	}
	return tr
}

func TestTheToolListsFiveKindsWithSchemas(t *testing.T) {
	a := newAgent(t, core(t))
	a.send("initialize", map[string]any{"protocolVersion": "2025-03-26"})
	var init struct {
		Capabilities struct {
			Tools *struct{} `json:"tools"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(a.recv().Result, &init); err != nil || init.Capabilities.Tools == nil {
		t.Fatalf("initialize: capabilities %+v, %v; want tools", init, err)
	}
	a.send("tools/list", nil)
	var list struct {
		Tools []struct {
			Name        string `json:"name"`
			InputSchema struct {
				Properties struct {
					Kind struct {
						Enum []string `json:"enum"`
					} `json:"kind"`
				} `json:"properties"`
				OneOf []json.RawMessage `json:"oneOf"`
			} `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(a.recv().Result, &list); err != nil || len(list.Tools) != 1 || list.Tools[0].Name != "aval_ui" {
		t.Fatalf("tools/list = %+v, %v; want aval_ui", list, err)
	}
	s := list.Tools[0].InputSchema
	want := []string{"review", "checklist", "kanban", "form", "table"}
	if !slices.Equal(s.Properties.Kind.Enum, want) || len(s.OneOf) != 5 {
		t.Errorf("kinds %v with %d schemas, want %v with 5", s.Properties.Kind.Enum, len(s.OneOf), want)
	}
}

func TestAnUnknownKindNamesTheFive(t *testing.T) {
	a := newAgent(t, core(t))
	r := a.call(map[string]any{"kind": "chart", "payload": map[string]any{}})
	if !r.IsError {
		t.Fatalf("an unknown kind succeeded: %s", r.text())
	}
	for _, k := range genui.Kinds() {
		if !strings.Contains(r.text(), k) {
			t.Errorf("error %q does not name %s", r.text(), k)
		}
	}
}

func TestAMissingCoreIsAToolError(t *testing.T) {
	t.Chdir(t.TempDir())
	a := newAgent(t, "nothing.sock")
	r := a.call(map[string]any{"kind": "table", "payload": map[string]any{"columns": []any{}, "rows": []any{}}})
	if !r.IsError {
		t.Errorf("a missing core succeeded: %s", r.text())
	}
}
