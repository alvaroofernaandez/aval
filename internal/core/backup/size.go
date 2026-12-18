package backup

import (
	"io/fs"
	"path/filepath"
)

// SavedBytes is the size of a run's saved copies, the bytes it holds on disk.
// A copy that cannot be read counts what could be.
func SavedBytes(run Run, entries []Entry) int64 {
	var n int64
	for _, e := range entries {
		if e.Saved == "" {
			continue
		}
		_ = filepath.WalkDir(filepath.Join(run.Dir, e.Saved), func(_ string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if fi, err := d.Info(); err == nil {
					n += fi.Size()
				}
			}
			return nil
		})
	}
	return n
}
