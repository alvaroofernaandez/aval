//go:build unix

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeClaude puts a claude on a PATH of its own that appends its argv to a
// log and fails `mcp get`, as for a server that is not registered. It returns
// the PATH and a function that reads the log.
func fakeClaude(t *testing.T) (path string, calls func() string) {
	t.Helper()
	dir, log := t.TempDir(), filepath.Join(t.TempDir(), "calls")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\n[ \"$2\" = get ] && exit 1\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, func() string { b, _ := os.ReadFile(log); return string(b) }
}

func syncMCP(t *testing.T, path string, args ...string) (string, error) {
	t.Helper()
	repo, home := fakeMachine(t)
	for _, d := range []string{"skills", "config/claude/commands", "config/claude/agents"} {
		if err := os.MkdirAll(filepath.Join(repo, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	c := cmdIO{stdout: &out, stderr: &out, env: func(k string) string { return map[string]string{"PATH": path}[k] }}
	err := runSyncMCP(repo, home, args, false, c, englishTr)
	return out.String(), err
}

func TestSyncRegistersTheServerWithClaudeCode(t *testing.T) {
	path, calls := fakeClaude(t)
	out, err := syncMCP(t, path)
	if err != nil || !strings.Contains(calls(), "mcp add-json aval-ui") || !strings.Contains(calls(), "--scope user") {
		t.Errorf("err %v, calls %q; want add-json aval-ui at user scope\n%s", err, calls(), out)
	}
}

func TestSyncDryRunPlansTheRegistrationAndRunsNothing(t *testing.T) {
	path, calls := fakeClaude(t)
	out, err := syncMCP(t, path, "--dry-run")
	if err != nil || calls() != "" || !strings.Contains(out, "aval-ui") {
		t.Errorf("err %v, calls %q; want the plan naming aval-ui and no claude call\n%s", err, calls(), out)
	}
}

func TestSyncCheckAndAMissingClaudeRegisterNothing(t *testing.T) {
	path, calls := fakeClaude(t)
	if _, err := syncMCP(t, path, "--check"); calls() != "" {
		t.Errorf("--check (err %v) called claude: %q", err, calls())
	}
	if out, err := syncMCP(t, t.TempDir()); err != nil || strings.Contains(out, "Claude Code") {
		t.Errorf("no claude on PATH: err %v, want success and no mention of it\n%s", err, out)
	}
}
