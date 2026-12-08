package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/alvaroofernaandez/aval/internal/core/backup"
)

var (
	// ErrDoctorFailed is an update whose post-check failed; the previous
	// binary was restored.
	ErrDoctorFailed = errors.New("update: doctor failed after the update")
	// ErrNoPrevious is a --rollback with no recorded earlier version, or whose
	// backup is gone.
	ErrNoPrevious = errors.New("update: no previous version to roll back to")
	// ErrRestoreFailed is a restore that could not put the old binary back.
	ErrRestoreFailed = errors.New("update: restoring the previous binary failed")
)

// state is the one thing an update remembers: which version the last update
// replaced and which backup run holds its binary.
type state struct {
	Version string `json:"version"`
	Run     string `json:"run"`
}

func (e *Engine) readState() (state, error) {
	var st state
	b, err := os.ReadFile(e.StatePath)
	if err != nil {
		return st, ErrNoPrevious
	}
	if err := json.Unmarshal(b, &st); err != nil || st.Run == "" {
		return state{}, ErrNoPrevious
	}
	return st, nil
}

func (e *Engine) writeState(st state) error {
	if err := os.MkdirAll(filepath.Dir(e.StatePath), 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(st)
	return backup.WriteFileAtomic(e.StatePath, b, 0o644)
}

// install backs the running binary up, swaps in bin and runs the doctor on
// it. A failing doctor restores the backup on the spot.
func (e *Engine) install(ctx context.Context, res Result, bin []byte) (Result, error) {
	rec := e.Store.Begin()
	rec.SetOrigin("update")
	if err := rec.SetPending(); err != nil {
		return res, err
	}
	if _, err := rec.Snapshot(e.Exe); err != nil {
		return res, fmt.Errorf("update: back up %s: %w", e.Exe, err)
	}
	if err := e.FS.Replace(e.Exe, bin, 0o755); err != nil {
		_ = rec.Fail("replace failed")
		return res, fmt.Errorf("update: replace %s: %w", e.Exe, err)
	}
	if err := rec.Wrote(e.Exe); err != nil {
		return res, err
	}

	if e.Doctor != nil {
		if derr := e.Doctor(ctx, e.Exe); derr != nil {
			run := e.Store.LoadRun(rec.Dir())
			_, rerr := e.Store.Restore(run, backup.RestoreOptions{})
			_ = rec.Fail("doctor failed after the update")
			if rerr != nil {
				return res, fmt.Errorf("%w: %w (doctor: %w)", ErrDoctorFailed, ErrRestoreFailed, derr)
			}
			res.RolledBack = true
			return res, fmt.Errorf("%w: %w", ErrDoctorFailed, derr)
		}
	}

	run, _, err := rec.Commit()
	if err != nil {
		return res, err
	}
	if err := e.record(run, e.Current.Version); err != nil {
		return res, err
	}
	res.Applied = true
	return res, nil
}

// record pins the run holding the old binary, so retention never eats it, and
// notes the version it holds. The previous pin is lifted.
func (e *Engine) record(run backup.Run, version string) error {
	if old, err := e.readState(); err == nil && old.Run != run.ID {
		_ = e.Store.Pin(old.Run, false)
	}
	if err := e.Store.Pin(run.ID, true); err != nil {
		return err
	}
	return e.writeState(state{Version: version, Run: run.ID})
}

// RollbackResult is what Rollback restored.
type RollbackResult struct {
	Version string
}

// Rollback puts back the binary saved before the last update. It uses no
// network: the copy is already in the backup store.
func (e *Engine) Rollback(ctx context.Context) (RollbackResult, error) {
	st, err := e.readState()
	if err != nil {
		return RollbackResult{}, err
	}
	run, err := e.Store.Resolve(st.Run)
	if err != nil {
		return RollbackResult{}, fmt.Errorf("%w: %w", ErrNoPrevious, err)
	}
	if err := ctx.Err(); err != nil {
		return RollbackResult{}, err
	}
	if _, err := e.Store.Restore(run, backup.RestoreOptions{}); err != nil {
		return RollbackResult{}, fmt.Errorf("%w: %w", ErrRestoreFailed, err)
	}
	_ = e.Store.Pin(run.ID, false)
	_ = os.Remove(e.StatePath)
	return RollbackResult{Version: st.Version}, nil
}
