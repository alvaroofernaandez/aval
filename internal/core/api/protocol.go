// Package api is the protocol of aval core and its server: JSON lines over a
// unix socket, one request, response or event per line (docs/core-protocol.md).
// The types build on every OS; the server is unix only.
package api

import (
	"errors"
	"fmt"
	"path/filepath"
)

// ErrRunning is another server holding the state dir.
var ErrRunning = errors.New("aval core: already running")

// RunningError is a second server on a state dir whose lock another one
// holds. It matches ErrRunning.
type RunningError struct{ Dir string }

func (e *RunningError) Error() string {
	return fmt.Sprintf("aval core: already running on %s", e.Dir)
}

func (e *RunningError) Is(target error) bool { return target == ErrRunning }

// SocketPath is where the server listens: $XDG_RUNTIME_DIR/aval/core.sock when
// that variable is absolute, else core.sock in stateDir.
func SocketPath(env func(string) string, stateDir string) string {
	if run := env("XDG_RUNTIME_DIR"); filepath.IsAbs(run) {
		return filepath.Join(run, "aval", "core.sock")
	}
	return filepath.Join(stateDir, "core.sock")
}
