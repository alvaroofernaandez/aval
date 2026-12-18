//go:build !windows

package api

import "path/filepath"

// SocketPath is where the server listens: $XDG_RUNTIME_DIR/aval/core.sock when
// that variable is absolute, else core.sock in stateDir.
func SocketPath(env func(string) string, stateDir string) string {
	if run := env("XDG_RUNTIME_DIR"); filepath.IsAbs(run) {
		return filepath.Join(run, "aval", "core.sock")
	}
	return filepath.Join(stateDir, "core.sock")
}
