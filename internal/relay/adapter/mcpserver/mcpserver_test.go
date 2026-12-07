package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

func testOpts() Options {
	return Options{
		Chain: "tree-a", Adopter: "chat-a",
		Policy: relay.DefaultPolicy(),
		Now:    func() time.Time { return time.Unix(1000, 0) },
	}
}

type reply struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code int `json:"code"`
	} `json:"error"`
}

// session runs requests (method, params) through one server and returns the
// replies by id (the position, from 1). Notifications get no reply.
func session(t *testing.T, opt Options, calls ...[2]any) map[int]reply {
	t.Helper()
	var in bytes.Buffer
	in.WriteString(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"mystery-agent","version":"1"}}}` + "\n")
	for i, c := range calls {
		raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": i + 1, "method": c[0], "params": c[1]})
		in.Write(append(raw, '\n'))
	}
	var out bytes.Buffer
	if err := Serve(context.Background(), &in, &out, opt); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	got := map[int]reply{}
	for _, line := range strings.Split(out.String(), "\n") {
		if line == "" {
			continue
		}
		var r struct {
			ID int `json:"id"`
			reply
		}
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("reply %q: %v", line, err)
		}
		got[r.ID] = r.reply
	}
	return got
}

func TestMCP_ProtocolErrors(t *testing.T) {
	got := session(t, testOpts(), [2]any{"no/such/method", map[string]any{}})
	if got[1].Error == nil || got[1].Error.Code != -32601 {
		t.Fatalf("unknown method reply = %+v, want -32601", got[1])
	}
	var out bytes.Buffer
	if err := Serve(context.Background(), strings.NewReader("{not json\n"), &out, testOpts()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "-32700") {
		t.Fatalf("malformed input reply = %q, want a parse error", out.String())
	}
}

func TestMCP_InitializeAndPing(t *testing.T) {
	got := session(t, testOpts(), [2]any{"ping", map[string]any{}})
	if got[0].Error != nil || !strings.Contains(string(got[0].Result), `"aval-relay"`) {
		t.Fatalf("initialize reply = %+v, want the server info", got[0])
	}
	if got[1].Error != nil || string(got[1].Result) != "{}" {
		t.Fatalf("ping reply = %+v, want an empty result", got[1])
	}
}
