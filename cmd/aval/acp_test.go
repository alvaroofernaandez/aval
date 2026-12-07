package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

const acpEditorInput = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}
{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"/work","mcpServers":[]}}
`

func TestAcp_ProxiesTheEditorToTheAgent(t *testing.T) {
	var prompts []string
	var out, errb bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(acpEditorInput), stdout: &out, stderr: &errb,
		env: envMap(withHomeVars(map[string]string{"XDG_STATE_HOME": t.TempDir()})), agent: stubAgent(t, &prompts)}
	if err := runAcp([]string{"--", "stub-agent", "--acp"}, uiFlags{}, c); err != nil {
		t.Fatalf("acp: %v (stderr %q)", err, errb.String())
	}
	for _, want := range []string{`"id":1`, `"protocolVersion":1`, `"id":2`, `"sessionId":"s1"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("editor output lacks %s:\n%s", want, out.String())
		}
	}
}

func TestAcp_UsageErrors(t *testing.T) {
	for _, args := range [][]string{{}, {"stub-agent"}, {"--"}, {"--bogus", "--", "agent"}} {
		c := cmdIO{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, env: envMap(nil)}
		var u *usageError
		if err := runAcp(args, uiFlags{}, c); !errors.As(err, &u) {
			t.Errorf("%v: err = %v, want a usage error", args, err)
		}
	}
}
