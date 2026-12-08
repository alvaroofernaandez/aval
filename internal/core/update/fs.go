package update

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/alvaroofernaandez/aval/internal/core/backup"
)

// osFS is the real file system.
type osFS struct{}

// NewFS returns the real file system.
func NewFS() FS { return osFS{} }

func (osFS) Stage(name string, data []byte) (string, func(), error) {
	dir, err := os.MkdirTemp("", "aval-update-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	return p, cleanup, nil
}

// Replace swaps the binary in place. Windows refuses to overwrite a running
// executable but lets it be renamed, so the old file steps aside first.
func (osFS) Replace(path string, data []byte, mode os.FileMode) error {
	if runtime.GOOS == "windows" {
		old := path + ".old"
		_ = os.Remove(old)
		if err := os.Rename(path, old); err != nil {
			return err
		}
	}
	return backup.WriteFileAtomic(path, data, mode)
}
