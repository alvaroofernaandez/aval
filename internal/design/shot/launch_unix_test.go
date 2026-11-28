//go:build !windows

package shot

import (
	"os"
	"syscall"
)

const aliveSupported = true

func alive(pid int) bool {
	p, err := os.FindProcess(pid)
	return err == nil && p.Signal(syscall.Signal(0)) == nil
}
