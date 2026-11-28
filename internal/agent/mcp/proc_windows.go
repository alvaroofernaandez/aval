//go:build windows

package mcp

import (
	"os/exec"
	"strconv"
)

func own(cmd *exec.Cmd) {}

// kill ends the server and its helpers: taskkill /T walks the process tree.
func kill(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	if exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run() != nil {
		_ = cmd.Process.Kill()
	}
}
