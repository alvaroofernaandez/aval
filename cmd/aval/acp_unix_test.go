//go:build !windows

package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestAcp_NoAgentLeftAfterStdinCloses(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	t.Setenv("AVAL_SCRUB_CHILD", "acp")
	t.Setenv("AVAL_CHILD_PID", pidFile)
	c := cmdIO{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard,
		env: envMap(withHomeVars(map[string]string{"XDG_STATE_HOME": t.TempDir()}))}
	if err := runAcp([]string{"--", os.Args[0]}, uiFlags{}, c); err != nil {
		t.Fatalf("acp: %v", err)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("the agent never started: %v", err)
	}
	pid, _ := strconv.Atoi(string(raw))
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("agent %d after stdin closed: kill 0 = %v, want ESRCH (gone)", pid, err)
	}
}
