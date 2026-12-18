//go:build unix

package pty

import "syscall"

// alive reports whether pid still runs. An orphan is reaped by init, so the
// caller polls until it is gone.
func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }
