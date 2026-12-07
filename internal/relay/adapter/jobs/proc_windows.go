//go:build windows

package jobs

import (
	"errors"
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

// startDetached starts the supervisor with no console, in its own process
// group and, when allowed, outside the chat's job object. A job object that
// forbids breakaway (CI runners) fails CreateProcess with access denied: then
// it starts without breakaway. Unverified on a real Windows desktop.
func startDetached(name string, args []string) (*exec.Cmd, error) {
	for _, flags := range []uint32{detachedProcess | createNewProcessGrp | createBreakawayJob, detachedProcess | createNewProcessGrp} {
		cmd := exec.Command(name, args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		if err := cmd.Start(); !errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
			return cmd, err
		}
	}
	return nil, syscall.ERROR_ACCESS_DENIED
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
