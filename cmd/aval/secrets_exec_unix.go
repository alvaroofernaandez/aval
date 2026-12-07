//go:build !windows

package main

import (
	"os"
	"os/signal"
	"syscall"
)

// execReplace replaces the process, so signals and the exit code are the
// child's own.
func execReplace(path string, argv, env []string) error { return syscall.Exec(path, argv, env) }

// notifySignals reports the SIGINT and SIGTERM aval receives, so a parent that
// stays alive to scrub output can pass them to its child. Call it before the
// child starts: from then on a Ctrl-C no longer kills aval first.
func notifySignals() (<-chan os.Signal, func()) {
	ch := make(chan os.Signal, 2)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	return ch, func() { signal.Stop(ch) }
}
