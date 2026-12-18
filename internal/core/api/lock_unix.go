//go:build unix

package api

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// lockDir takes the exclusive lock of dir. The kernel drops it when the
// process dies, so a crash never leaves the state dir locked.
func lockDir(dir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, "core.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, &RunningError{Dir: dir}
		}
		return nil, err
	}
	return f, nil
}
