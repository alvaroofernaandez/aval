//go:build windows

package jobs

import (
	"os/exec"
	"strconv"
	"syscall"
)

const (
	detachedProcess     = 0x00000008
	createBreakawayJob  = 0x01000000
	stillActive         = 259
	processQueryLimited = 0x1000
	createNewProcessGrp = syscall.CREATE_NEW_PROCESS_GROUP
)

// detach starts the supervisor with no console, in its own process group and
// outside the job object of the chat that started it, so closing that chat
// does not end it. Unverified on Windows: no Windows host was available.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: detachedProcess | createBreakawayJob | createNewProcessGrp}
}

// processAlive reports whether pid is a process that has not exited.
func processAlive(pid int) bool {
	h, err := syscall.OpenProcess(processQueryLimited, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	return syscall.GetExitCodeProcess(h, &code) == nil && code == stillActive
}

// killTree ends the supervisor and what it started with taskkill /T.
func killTree(pid int) error {
	return exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid)).Run()
}
