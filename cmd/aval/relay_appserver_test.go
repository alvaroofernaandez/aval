package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay/adapter/jsonrpc"
)

// stubAppServer is a Codex app-server in the test process; it records each
// method it gets, with its params, and the argv it was started with.
type stubAppServer struct {
	mu     sync.Mutex
	calls  []string
	params map[string]json.RawMessage
	argv   []string
}

func (s *stubAppServer) start(argv []string, _ string, _ io.Writer) (agentProc, error) {
	s.argv = argv
	fromServer, serverOut := io.Pipe()
	serverIn, toServer := io.Pipe()
	rec := func(method string, params json.RawMessage) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.calls = append(s.calls, method)
		s.params[method] = params
	}
	jsonrpc.New(serverIn, serverOut, jsonrpc.Options{
		OmitVersion: true,
		Notify:      rec,
		Request: func(method string, params json.RawMessage) (any, error) {
			rec(method, params)
			if method == "thread/start" {
				return map[string]any{"thread": map[string]any{"id": "th1"}}, nil
			}
			return map[string]any{}, nil
		},
	})
	stop := func() error { serverOut.Close(); toServer.Close(); return nil }
	return agentProc{r: fromServer, w: toServer, stop: stop}, nil
}

func runAppServer(t *testing.T, args ...string) (*stubAppServer, string, error) {
	t.Helper()
	s := &stubAppServer{params: map[string]json.RawMessage{}}
	var out bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: io.Discard, env: envMap(withHomeVars(nil)), agent: s.start}
	err := runRelay(append([]string{"appserver"}, args...), uiFlags{}, c)
	return s, out.String(), err
}

func TestAppServer_CommandInjectsThenCompactsAThreadItOwns(t *testing.T) {
	s, out, err := runAppServer(t, "--sock", "/tmp/x.sock", "--thread", "th9", "--text", "capsule", "--compact")
	if err != nil {
		t.Fatalf("relay appserver: %v", err)
	}
	want := []string{"initialize", "initialized", "thread/inject_items", "thread/compact/start"}
	if !reflect.DeepEqual(s.calls, want) {
		t.Fatalf("calls = %q, want %q", s.calls, want)
	}
	if want := []string{"codex", "app-server"}; !reflect.DeepEqual(s.argv, want) {
		t.Fatalf("argv = %q, want %q", s.argv, want)
	}
	var inj struct {
		ThreadID string
		Items    []struct {
			Role    string
			Content []struct{ Text string }
		}
	}
	if err := json.Unmarshal(s.params["thread/inject_items"], &inj); err != nil || inj.ThreadID != "th9" || len(inj.Items) != 1 || inj.Items[0].Content[0].Text != "capsule" {
		t.Fatalf("inject_items = %s (%v), want th9 and the capsule", s.params["thread/inject_items"], err)
	}
	if !strings.Contains(out, "th9") {
		t.Fatalf("stdout = %q, want the thread named", out)
	}
}

func TestAppServer_CommandStartsAThreadWhenNoneIsNamed(t *testing.T) {
	s, _, err := runAppServer(t, "--text", "capsule")
	if err != nil {
		t.Fatalf("relay appserver: %v", err)
	}
	want := []string{"initialize", "initialized", "thread/start", "thread/inject_items"}
	if !reflect.DeepEqual(s.calls, want) {
		t.Fatalf("calls = %q, want %q", s.calls, want)
	}
}

func TestAppServer_CommandNeedsTextOrCompact(t *testing.T) {
	_, _, err := runAppServer(t, "--thread", "th1")
	var u *usageError
	if !errors.As(err, &u) {
		t.Fatalf("err = %v, want a usage error", err)
	}
}
