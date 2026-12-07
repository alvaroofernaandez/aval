package claude_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
	"github.com/alvaroofernaandez/aval/internal/core/agentcfg/claude"
)

var uiServer = agentcfg.MCPServer{Name: "aval-ui", Command: "aval", Args: []string{"ctl", "ui-mcp"}}

// fakeCLI records the argv of every call; get answers with got, or fails when
// got is empty (no such server).
type fakeCLI struct {
	got   string
	calls [][]string
}

func (f *fakeCLI) run(args ...string) ([]byte, error) {
	f.calls = append(f.calls, args)
	if args[1] == "get" && f.got == "" {
		return nil, errors.New("exit status 1")
	}
	return []byte(f.got), nil
}

func TestRegisterAddsAMissingServerToTheUserScope(t *testing.T) {
	f := &fakeCLI{}
	out, err := claude.RegisterMCP(f.run, []agentcfg.MCPServer{uiServer}, nil, false)
	want := [][]string{
		{"mcp", "get", "aval-ui"},
		{"mcp", "add-json", "aval-ui", `{"type":"stdio","command":"aval","args":["ctl","ui-mcp"]}`, "--scope", "user"},
	}
	if err != nil || !reflect.DeepEqual(f.calls, want) || !reflect.DeepEqual(out, []claude.MCPOutcome{{"aval-ui", claude.MCPRegister}}) {
		t.Errorf("calls %q, outcomes %v, err %v; want %q registered", f.calls, out, err, want)
	}
}

func TestRegisterLeavesAnExistingServerAlone(t *testing.T) {
	cases := []struct{ name, got, action string }{
		{"aval's own", "aval-ui:\n  Command: aval\n  Args: ctl ui-mcp\n", claude.MCPKeep},
		{"someone else's", "aval-ui:\n  Command: node\n  Args: mine.js\n", claude.MCPConflict},
	}
	for _, c := range cases {
		f := &fakeCLI{got: c.got}
		out, err := claude.RegisterMCP(f.run, []agentcfg.MCPServer{uiServer}, nil, false)
		if err != nil || len(f.calls) != 1 || len(out) != 1 || out[0].Action != c.action {
			t.Errorf("%s: calls %q, outcomes %v, err %v; want only a get and %s", c.name, f.calls, out, err, c.action)
		}
	}
}

func TestRegisterDryRunAndDeniedRunNothing(t *testing.T) {
	f := &fakeCLI{}
	out, err := claude.RegisterMCP(f.run, []agentcfg.MCPServer{uiServer}, nil, true)
	if err != nil || len(f.calls) != 0 || len(out) != 1 || out[0].Action != claude.MCPRegister {
		t.Errorf("dry run: calls %q, outcomes %v, err %v; want no call and a planned register", f.calls, out, err)
	}
	out, err = claude.RegisterMCP(f.run, []agentcfg.MCPServer{uiServer}, []string{"aval-ui"}, false)
	if err != nil || len(f.calls) != 0 || len(out) != 0 {
		t.Errorf("denied: calls %q, outcomes %v, err %v; want nothing", f.calls, out, err)
	}
}

func TestRegisterReturnsTheFailureOfAdd(t *testing.T) {
	boom := errors.New("boom")
	cli := func(args ...string) ([]byte, error) {
		if strings.HasPrefix(args[1], "add") {
			return nil, boom
		}
		return nil, errors.New("not found")
	}
	if _, err := claude.RegisterMCP(cli, []agentcfg.MCPServer{uiServer}, nil, false); !errors.Is(err, boom) {
		t.Errorf("err = %v, want the add failure", err)
	}
}
