package run

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ErrRunning is a start of a task item that already has an active run.
var ErrRunning = errors.New("run: the task is already running")

// ErrNoRun is an id no run has.
var ErrNoRun = errors.New("run: no such run")

// State is where a run is. Done and Stopped are final.
type State string

const (
	Preparing State = "preparing"
	Running   State = "running"
	Waiting   State = "waiting"
	Blocked   State = "blocked"
	Done      State = "done"
	Stopped   State = "stopped"
)

// Active is a run that has not ended.
func (s State) Active() bool { return s != Done && s != Stopped }

// Run is one launched task item; it is stored as <ID>.json. ID is also the
// name of its worktree and branch.
type Run struct {
	ID       string    `json:"id"`
	File     string    `json:"file"`
	Item     string    `json:"item"`
	Title    string    `json:"title,omitempty"` // the item's text; empty in runs started before it was recorded
	Path     string    `json:"path"`
	Branch   string    `json:"branch"`
	Terminal string    `json:"terminal"`
	State    State     `json:"state"`
	Started  time.Time `json:"started"`
	Tests    Tests     `json:"tests,omitzero"` // the agent's last test run; zero before one is seen
}

// Store keeps the runs, one file each, in Dir.
type Store struct{ Dir string }

func (s Store) file(id string) string { return filepath.Join(s.Dir, id+".json") }

// Claim records r as a new run. An active run with the same ID refuses it,
// whoever made it: the file is created exclusively. A finished one is replaced.
func (s Store) Claim(r Run) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	r.Started = r.Started.UTC() // one zone on disk, so a reload is deterministic
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.file(r.ID), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		old, lerr := s.Load(r.ID)
		if lerr != nil {
			return lerr
		}
		if old.State.Active() {
			return fmt.Errorf("%w: %s", ErrRunning, r.ID)
		}
		return s.Save(r)
	}
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// Save replaces the record of r, all or nothing.
func (s Store) Save(r Run) error {
	r.Started = r.Started.UTC() // one zone on disk, so a reload is deterministic
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tmp := s.file(r.ID) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.file(r.ID))
}

// Load is the run id, or ErrNoRun.
func (s Store) Load(id string) (Run, error) {
	b, err := os.ReadFile(s.file(id))
	if errors.Is(err, fs.ErrNotExist) {
		return Run{}, fmt.Errorf("%w: %s", ErrNoRun, id)
	}
	if err != nil {
		return Run{}, err
	}
	var r Run
	if err := json.Unmarshal(b, &r); err != nil {
		return Run{}, fmt.Errorf("run: %s: %w", s.file(id), err)
	}
	return r, nil
}

// List is every run, oldest first.
func (s Store) List() ([]Run, error) {
	ents, err := os.ReadDir(s.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var runs []Run
	for _, e := range ents {
		if id, ok := strings.CutSuffix(e.Name(), ".json"); ok {
			r, err := s.Load(id)
			if err != nil {
				return nil, err
			}
			runs = append(runs, r)
		}
	}
	slices.SortFunc(runs, func(a, b Run) int {
		if c := a.Started.Compare(b.Started); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return runs, nil
}

// Delete forgets the run id.
func (s Store) Delete(id string) error {
	if err := os.Remove(s.file(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
