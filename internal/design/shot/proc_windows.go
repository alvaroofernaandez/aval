//go:build windows

package shot

import (
	"os/exec"
	"strconv"
)

func own(cmd *exec.Cmd) {}

// kill ends the browser and its helpers: taskkill /T walks the process tree.
func kill(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	if exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run() != nil {
		_ = cmd.Process.Kill()
	}
}
