package appserver

import (
	"context"
	"encoding/json"
	"io"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/jsonrpc"
)

// fakeServer is a Codex app-server: it records each message it gets, in order.
type fakeServer struct {
	mu   sync.Mutex
	log  []string
	args map[string]json.RawMessage
	conn *jsonrpc.Conn
}

func startServer(t *testing.T) (*fakeServer, *Client) {
	t.Helper()
	fromServer, serverOut := io.Pipe()
	serverIn, toServer := io.Pipe()
	t.Cleanup(func() { serverOut.Close(); toServer.Close() })
	s := &fakeServer{args: map[string]json.RawMessage{}}
	rec := func(method string, params json.RawMessage) {
		s.mu.Lock()
		s.log = append(s.log, method)
		s.args[method] = params
		s.mu.Unlock()
	}
	s.conn = jsonrpc.New(serverIn, serverOut, jsonrpc.Options{
		OmitVersion: true,
		Notify:      rec,
		Request: func(method string, params json.RawMessage) (any, error) {
			rec(method, params)
			switch method {
			case "thread/start":
				return map[string]any{"thread": map[string]any{"id": "th1"}}, nil
			}
			return map[string]any{}, nil
		},
	})
	return s, New(fromServer, toServer)
}

func (s *fakeServer) calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.log...)
}

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return c
}

func TestAppServer_InjectItemsThenCompact(t *testing.T) {
	s, c := startServer(t)
	if err := c.Initialize(ctx(t)); err != nil {
		t.Fatal(err)
	}
	id, err := c.StartThread(ctx(t), "/work")
	if err != nil || id != "th1" {
		t.Fatalf("StartThread = %q, %v", id, err)
	}
	item := json.RawMessage(`{"type":"message","role":"user","content":[{"type":"input_text","text":"capsule"}]}`)
	if err := c.InjectItems(ctx(t), id, []json.RawMessage{item}); err != nil {
		t.Fatal(err)
	}
	if err := c.Compact(ctx(t), id); err != nil {
		t.Fatal(err)
	}
	want := []string{"initialize", "initialized", "thread/start", "thread/inject_items", "thread/compact/start"}
	if got := s.calls(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q, want %q", got, want)
	}
	var inj struct {
		ThreadID string            `json:"threadId"`
		Items    []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(s.args["thread/inject_items"], &inj); err != nil || inj.ThreadID != "th1" || len(inj.Items) != 1 || string(inj.Items[0]) != string(item) {
		t.Fatalf("inject_items params = %s, want the thread and the raw item", s.args["thread/inject_items"])
	}
	if string(s.args["thread/compact/start"]) != `{"threadId":"th1"}` {
		t.Fatalf("compact params = %s", s.args["thread/compact/start"])
	}
}

func TestAppServer_TokenUsageIsAnExactReading(t *testing.T) {
	s, c := startServer(t)
	if err := c.Initialize(ctx(t)); err != nil {
		t.Fatal(err)
	}
	for _, total := range []int{30_000, 90_000} {
		_ = s.conn.Notify("thread/tokenUsage/updated", map[string]any{
			"threadId": "th1", "turnId": "t",
			"tokenUsage": map[string]any{"total": map[string]any{"totalTokens": total}, "modelContextWindow": 200_000},
		})
	}
	// Notifications are handled in order on the read loop, so once a later
	// request is answered both updates have been read.
	_ = s.conn.Call(ctx(t), "ping", nil, nil)
	got := c.Reading("th1")
	want := relay.Reading{Tokens: 90_000, Window: 200_000, ErrPct: 0.02, FloorTokens: 30_000, Source: relay.SourceExact}
	if got != want {
		t.Fatalf("reading = %+v, want %+v", got, want)
	}
}
