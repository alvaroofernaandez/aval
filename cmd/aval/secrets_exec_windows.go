//go:build windows

package main

import "os"

// execReplace runs the child and ends with its exit code: Windows has no exec.
func execReplace(path string, argv, env []string) error {
	return runChild(path, argv, env, os.Stdin, os.Stdout, os.Stderr)
}

// notifySignals has nothing to forward on Windows: a Ctrl-C reaches every
// process on the console, the child included.
func notifySignals() (<-chan os.Signal, func()) { return nil, func() {} }
