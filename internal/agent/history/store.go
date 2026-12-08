package history

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Load reads the index at path; a missing, unreadable or foreign-version file
// is an empty index, because the index is only a cache.
func Load(path string) Index {
	b, err := os.ReadFile(path)
	if err != nil {
		return Index{}
	}
	var idx Index
	if json.Unmarshal(b, &idx) != nil || idx.Version != Version {
		return Index{}
	}
	return idx
}

// Save writes idx to path, creating its directory, atomically and private to
// the user.
func Save(path string, idx Index) error {
	b, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".history-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil { // CreateTemp makes the file 0600
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Update loads the index at path, brings it up to date with roots and saves it
// only when something changed. A save error is returned with the usable index.
func Update(roots []Root, path string, redact func(string) string) (Index, Stats, error) {
	prev := Load(path)
	idx, st := Build(prev, roots, redact)
	if st.Scanned == 0 && st.Removed == 0 && prev.Version == Version {
		return idx, st, nil
	}
	return idx, st, Save(path, idx)
}
