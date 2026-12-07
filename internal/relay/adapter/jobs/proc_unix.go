//go:build !windows

package jobs

import (
	"errors"
	"os/exec"
	"syscall"
)

// detach puts the supervisor in a session of its own: it ends with no
// terminal, no parent and no process group of the chat that started it.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

// processAlive reports whether a process with pid exists (EPERM means it does).
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// killTree kills the supervisor's whole process group: the supervisor leads
// its own session, so the group is the job and what it started.
func killTree(pid int) error { return syscall.Kill(-pid, syscall.SIGKILL) }
