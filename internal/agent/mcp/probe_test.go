package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	fakeTools        = `[{"name":"search","description":"find things","inputSchema":{"type":"object"}},{"name":"fetch","description":"get one","inputSchema":{"type":"object"}}]`
	fakeInstructions = "Use search first."
)

// The test binary doubles as a minimal MCP server over stdio.
func TestMain(m *testing.M) {
	switch os.Getenv("AVAL_FAKE_MCP") {
	case "ok":
		fakeServer(false)
		return
	case "noisy":
		fakeServer(true)
		return
	case "hang":
		select {}
	}
	os.Exit(m.Run())
}

func fakeServer(noisy bool) {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var req struct {
			ID     *int   `json:"id"`
			Method string `json:"method"`
		}
		if json.Unmarshal(in.Bytes(), &req) != nil || req.ID == nil {
			continue // a notification
		}
		if noisy {
			os.Stdout.WriteString("starting up...\n")
		}
		switch req.Method {
		case "initialize":
			os.Stdout.WriteString(`{"jsonrpc":"2.0","id":` + itoa(*req.ID) + `,"result":{"protocolVersion":"2025-06-18","capabilities":{},"serverInfo":{"name":"fake","version":"1"},"instructions":"` + fakeInstructions + `"}}` + "\n")
		case "tools/list":
			os.Stdout.WriteString(`{"jsonrpc":"2.0","id":` + itoa(*req.ID) + `,"result":{"tools":` + fakeTools + `}}` + "\n")
		}
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func stdioServer(mode string) Server {
	return Server{Name: "fake", Scope: ScopeUser, Transport: "stdio", Enabled: true,
		def: definition{Command: os.Args[0], Env: map[string]string{"AVAL_FAKE_MCP": mode}}}
}

func wantTokens() int { return (len(fakeInstructions) + len(fakeTools) + 3) / 4 }

func TestProbeStdioEstimatesTokensDeterministically(t *testing.T) {
	for _, mode := range []string{"ok", "noisy"} {
		c := Probe(context.Background(), stdioServer(mode), 5*time.Second)
		if c.Status != StatusOK || c.Tools != 2 || c.Tokens != wantTokens() {
			t.Fatalf("%s: %+v, want ok, 2 tools, %d tokens", mode, c, wantTokens())
		}
	}
}

func TestProbeSilentServerIsNoData(t *testing.T) {
	start := time.Now()
	c := Probe(context.Background(), stdioServer("hang"), 300*time.Millisecond)
	if c.Status != StatusNoData || c.Reason == "" {
		t.Fatalf("%+v", c)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("the timeout was not honoured")
	}
}

func TestProbeMissingCommandIsNoData(t *testing.T) {
	s := Server{Name: "x", Transport: "stdio", def: definition{Command: "aval-no-such-mcp-server"}}
	if c := Probe(context.Background(), s, time.Second); c.Status != StatusNoData {
		t.Fatalf("%+v", c)
	}
}

func TestProbeHTTPJSONAndEventStream(t *testing.T) {
	for _, sse := range []bool{false, true} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer k" {
				http.Error(w, "no", http.StatusUnauthorized)
				return
			}
			var req struct {
				ID     *int   `json:"id"`
				Method string `json:"method"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.ID == nil {
				w.WriteHeader(http.StatusAccepted)
				return
			}
			var body string
			if req.Method == "initialize" {
				w.Header().Set("Mcp-Session-Id", "abc")
				body = `{"jsonrpc":"2.0","id":` + itoa(*req.ID) + `,"result":{"instructions":"` + fakeInstructions + `"}}`
			} else {
				if r.Header.Get("Mcp-Session-Id") != "abc" {
					http.Error(w, "session", http.StatusBadRequest)
					return
				}
				body = `{"jsonrpc":"2.0","id":` + itoa(*req.ID) + `,"result":{"tools":` + fakeTools + `}}`
			}
			if sse {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = w.Write([]byte("event: message\ndata: " + body + "\n\n"))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}))
		s := Server{Name: "h", Transport: "http", def: definition{URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer k"}}}
		c := Probe(context.Background(), s, 5*time.Second)
		srv.Close()
		if c.Status != StatusOK || c.Tokens != wantTokens() {
			t.Fatalf("sse=%v: %+v", sse, c)
		}
	}
}

func TestProbeConnectorsAreNeverProbed(t *testing.T) {
	c := Probe(context.Background(), Server{Name: "claude.ai Gmail", Scope: ScopeConnector, Transport: "claude.ai"}, time.Second)
	if c.Status != StatusNoData || !strings.Contains(c.Reason, "connector") {
		t.Fatalf("%+v", c)
	}
}

func TestProbeAllRunsInParallelAndKeepsEveryAnswer(t *testing.T) {
	servers := []Server{stdioServer("ok"), stdioServer("hang"), stdioServer("ok"), stdioServer("ok"), stdioServer("hang"), stdioServer("ok")}
	for i := range servers {
		servers[i].Name = "s" + itoa(i)
	}
	start := time.Now()
	got := ProbeAll(context.Background(), servers, 400*time.Millisecond, 4)
	if len(got) != 6 {
		t.Fatalf("got %d answers", len(got))
	}
	if got[Key(servers[0])].Status != StatusOK || got[Key(servers[1])].Status != StatusNoData {
		t.Fatalf("%+v", got)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("two hung servers must cost one timeout each in parallel, not serialise the list")
	}
}

func TestCostCacheRoundTripsByDefinitionHash(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "mcp-cost.json")
	c := LoadCache(path)
	s := stdioServer("ok")
	s.Hash = "h1"
	c.Put(s, Cost{Status: StatusOK, Tokens: 42, Tools: 2})
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	got, ok := LoadCache(path).Get(s)
	if !ok || got.Tokens != 42 {
		t.Fatalf("%+v %v", got, ok)
	}
	s.Hash = "h2" // the definition changed
	if _, ok := LoadCache(path).Get(s); ok {
		t.Fatal("a changed definition must miss the cache")
	}
	if _, ok := LoadCache(filepath.Join(t.TempDir(), "none.json")).Get(s); ok {
		t.Fatal("no file is an empty cache")
	}
}
