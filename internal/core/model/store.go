package model

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Version is the snapshot format this build reads and writes.
const Version = 1

var (
	ErrUnknownVersion = errors.New("model: unknown snapshot version")
	ErrCorruptJournal = errors.New("model: corrupt journal")
)

// VersionError is a snapshot in a format this build does not know. It
// matches ErrUnknownVersion.
type VersionError struct {
	Path    string
	Version int
}

func (e *VersionError) Error() string {
	return fmt.Sprintf("model: %s has snapshot version %d, this build reads %d", e.Path, e.Version, Version)
}

func (e *VersionError) Is(target error) bool { return target == ErrUnknownVersion }

// StateDir is where aval core keeps its state: $XDG_STATE_HOME/aval/core, or
// ~/.local/state/aval/core when the variable is unset or not absolute.
func StateDir() (string, error) {
	base := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "aval", "core"), nil
}

const (
	snapshotFile = "snapshot.json"
	journalFile  = "journal.jsonl"
)

// Store keeps the model in a directory: snapshot.json holds the model as of
// event seq, journal.jsonl the events after it, one JSON object per line.
type Store struct {
	dir string
	seq uint64
}

type snapshot struct {
	Version int    `json:"version"`
	Seq     uint64 `json:"seq"`
	Model   Model  `json:"model"`
}

// Load reads the model kept in dir, creating dir when missing: the snapshot,
// then the journal events past it. A last line cut short (a crash while
// appending) is dropped and cut from the file. Any other unreadable state
// returns an error (a VersionError for an unknown snapshot version) and is
// left on disk as it is.
func Load(dir string) (*Store, Model, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, Model{}, err
	}
	s := &Store{dir: dir}
	snap := snapshot{Version: Version}
	path := filepath.Join(dir, snapshotFile)
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, Model{}, err
	}
	if err == nil {
		// The version first: a newer format may not fit this build's types.
		var v struct{ Version int }
		if err := json.Unmarshal(b, &v); err != nil {
			return nil, Model{}, fmt.Errorf("model: %s: %w", path, err)
		}
		if v.Version != Version {
			return nil, Model{}, &VersionError{Path: path, Version: v.Version}
		}
		if err := json.Unmarshal(b, &snap); err != nil {
			return nil, Model{}, fmt.Errorf("model: %s: %w", path, err)
		}
		if err := snap.Model.Check(); err != nil {
			return nil, Model{}, fmt.Errorf("model: %s: %w", path, err)
		}
	}
	s.seq = snap.Seq
	m, err := s.replay(snap.Model)
	if err != nil {
		return nil, Model{}, err
	}
	return s, m, nil
}

// replay applies the journal events past s.seq to m and cuts a torn last line.
func (s *Store) replay(m Model) (Model, error) {
	journal := filepath.Join(s.dir, journalFile)
	j, err := os.ReadFile(journal)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return m, err
	}
	whole := bytes.LastIndexByte(j, '\n') + 1
	for i, line := range bytes.Split(j[:whole], []byte("\n")) {
		var e Event
		if len(line) == 0 {
			continue
		}
		if err := json.Unmarshal(line, &e); err != nil {
			return m, fmt.Errorf("%w: line %d: %w", ErrCorruptJournal, i+1, err)
		}
		if e.Seq <= s.seq {
			continue // already in the snapshot: a crash came before the journal was emptied
		}
		if e.Seq != s.seq+1 {
			return m, fmt.Errorf("%w: line %d: event %d after %d", ErrCorruptJournal, i+1, e.Seq, s.seq)
		}
		if m, err = m.Apply(e); err != nil {
			return m, fmt.Errorf("%w: line %d: %w", ErrCorruptJournal, i+1, err)
		}
		s.seq = e.Seq
	}
	if whole < len(j) {
		return m, os.Truncate(journal, int64(whole))
	}
	return m, nil
}

// Seq is the seq of the last event the store holds.
func (s *Store) Seq() uint64 { return s.seq }

// Append writes e to the journal as the next event and syncs it. Apply e to
// the model first: the journal holds only events that applied.
func (s *Store) Append(e Event) error {
	e.Seq = s.seq + 1
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(s.dir, journalFile), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	s.seq = e.Seq
	return nil
}

// Snapshot saves m, the model after every appended event, and empties the
// journal. It writes a temp file, syncs it and renames it over the snapshot, so
// a crash leaves the old snapshot or the new one, never half of one; journal
// events the snapshot already holds are skipped on load.
func (s *Store) Snapshot(m Model) error {
	b, err := json.Marshal(snapshot{Version: Version, Seq: s.seq, Model: m})
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, snapshotFile+".tmp")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(s.dir, snapshotFile)); err != nil {
		return err
	}
	if d, err := os.Open(s.dir); err == nil { // best effort: Windows cannot sync a directory
		_ = d.Sync()
		_ = d.Close()
	}
	err = os.Truncate(filepath.Join(s.dir, journalFile), 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Restore is the model after a daemon restart: a terminal that has not exited
// comes back Restoring, for the daemon to run its command again, unless it is
// marked NoRestart; then it comes back Exited with its last output.
func (m Model) Restore() Model {
	out := m.clone()
	for _, w := range out.Workspaces {
		for _, t := range w.Tabs {
			for p, x := range t.Panes {
				switch {
				case x.State == Exited:
				case x.NoRestart:
					x.State = Exited
				default:
					x.State = Restoring
				}
				t.Panes[p] = x
			}
		}
	}
	return out
}
