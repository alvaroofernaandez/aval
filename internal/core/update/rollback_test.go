package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/backup"
)

// withBackup wires the post-apply collaborators of an install.
func withBackup(t *testing.T, in *install) *backup.Store {
	t.Helper()
	home := t.TempDir()
	store := backup.NewStore(home)
	in.engine.Store = store
	in.engine.StatePath = filepath.Join(home, ".aval-backup", "update.json")
	in.engine.Doctor = func(context.Context, string) error { return nil }
	return store
}

func readExe(t *testing.T, in *install) string {
	t.Helper()
	b, err := os.ReadFile(in.exe)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// recordingFS fails the test when a binary is replaced before a backup run
// holding the old one exists.
type recordingFS struct {
	FS
	t      *testing.T
	store  *backup.Store
	exe    string
	sawRun bool
}

func (r *recordingFS) Replace(path string, data []byte, mode os.FileMode) error {
	runs, err := r.store.List()
	if err != nil || len(runs) != 1 {
		r.t.Fatalf("a replace with %d backup runs (err %v), want exactly 1 before it", len(runs), err)
	}
	entries, err := r.store.Load(runs[0])
	if err != nil || len(entries) != 1 || entries[0].Path != r.exe || !entries[0].Existed {
		r.t.Fatalf("the backup does not hold %s: %+v (err %v)", r.exe, entries, err)
	}
	r.sawRun = true
	return r.FS.Replace(path, data, mode)
}

// AC-4: the backup exists before the replace and is a run `aval restore` can
// put back (Resolve then Restore, the same calls the command makes).
func TestApplyBacksUpBeforeReplacingAndTheRunRestores(t *testing.T) {
	in := newInstall(t)
	store := withBackup(t, in)
	rfs := &recordingFS{FS: osFS{}, t: t, store: store, exe: in.exe}
	in.engine.FS = rfs

	if _, err := in.engine.Apply(context.Background(), Options{Channel: Stable}); err != nil {
		t.Fatal(err)
	}
	if !rfs.sawRun {
		t.Fatal("Replace never ran")
	}
	if got := readExe(t, in); got != "new-aval-binary" {
		t.Fatalf("binary = %q, want the new one", got)
	}

	run, err := store.Resolve("latest")
	if err != nil {
		t.Fatal(err)
	}
	if run.Pending {
		t.Fatal("a finished update left its run pending")
	}
	if _, err := store.Restore(run, backup.RestoreOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := readExe(t, in); got != oldBinary {
		t.Fatalf("after aval restore the binary = %q, want the old one", got)
	}
}

// The doctor runs on the new binary, after it is in place.
func TestDoctorSeesTheNewBinary(t *testing.T) {
	in := newInstall(t)
	withBackup(t, in)
	var seen string
	in.engine.Doctor = func(_ context.Context, exe string) error {
		b, _ := os.ReadFile(exe)
		seen = string(b)
		return nil
	}
	if _, err := in.engine.Apply(context.Background(), Options{Channel: Stable}); err != nil {
		t.Fatal(err)
	}
	if seen != "new-aval-binary" {
		t.Fatalf("doctor ran against %q, want the new binary", seen)
	}
}

// AC-5: a failing doctor restores the old binary on its own and says so.
func TestFailingDoctorRestoresAutomatically(t *testing.T) {
	in := newInstall(t)
	withBackup(t, in)
	boom := errors.New("doctor: 2 checks failed")
	in.engine.Doctor = func(context.Context, string) error { return boom }

	res, err := in.engine.Apply(context.Background(), Options{Channel: Stable})
	if !errors.Is(err, ErrDoctorFailed) || !errors.Is(err, boom) {
		t.Fatalf("err = %v, want ErrDoctorFailed wrapping the doctor error", err)
	}
	if !res.RolledBack || res.Applied {
		t.Fatalf("result = %+v, want rolled back and not applied", res)
	}
	if got := readExe(t, in); got != oldBinary {
		t.Fatalf("binary = %q, want the old one restored", got)
	}
	if _, err := os.Stat(in.engine.StatePath); !os.IsNotExist(err) {
		t.Fatalf("a rolled-back update recorded a previous version (stat err %v)", err)
	}
}

// AC-7: --rollback returns to the version recorded before the last update,
// pins the backup that holds it, and needs no network.
func TestRollbackReturnsToThePreviousVersion(t *testing.T) {
	in := newInstall(t)
	store := withBackup(t, in)
	if _, err := in.engine.Apply(context.Background(), Options{Channel: Stable}); err != nil {
		t.Fatal(err)
	}
	run, _ := store.Resolve("latest")
	if !run.Pinned {
		t.Fatal("the backup holding the previous version must be pinned, or retention eats it")
	}

	clock := &fakeClock{t: time.Unix(1_700_000_000, 0)}
	in.rel.clock, in.rel.cost, in.engine.Now = clock, time.Second, clock.Now
	calls, start := in.rel.calls, clock.Now()

	rb, err := in.engine.Rollback(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rb.Version != "0.9.0" {
		t.Fatalf("rolled back to %q, want 0.9.0", rb.Version)
	}
	if got := readExe(t, in); got != oldBinary {
		t.Fatalf("binary = %q, want the old one", got)
	}
	if in.rel.calls != calls || clock.Now().Sub(start) >= time.Second {
		t.Fatalf("rollback touched the release server (%d calls, %v on the fake clock)", in.rel.calls-calls, clock.Now().Sub(start))
	}

	if _, err := in.engine.Rollback(context.Background()); !errors.Is(err, ErrNoPrevious) {
		t.Fatalf("a second rollback: err = %v, want ErrNoPrevious", err)
	}
}

func TestRollbackWithoutAnUpdateHasNothingToRestore(t *testing.T) {
	in := newInstall(t)
	withBackup(t, in)
	before := snapshot(t, in.dir)
	if _, err := in.engine.Rollback(context.Background()); !errors.Is(err, ErrNoPrevious) {
		t.Fatalf("err = %v, want ErrNoPrevious", err)
	}
	if after := snapshot(t, in.dir); !sameSnapshot(before, after) {
		t.Fatal("the tree changed")
	}
}

// A backup run pruned or deleted by hand is reported, not guessed around.
func TestRollbackWithTheBackupGone(t *testing.T) {
	in := newInstall(t)
	store := withBackup(t, in)
	if _, err := in.engine.Apply(context.Background(), Options{Channel: Stable}); err != nil {
		t.Fatal(err)
	}
	run, _ := store.Resolve("latest")
	if err := os.RemoveAll(run.Dir); err != nil {
		t.Fatal(err)
	}
	if _, err := in.engine.Rollback(context.Background()); !errors.Is(err, ErrNoPrevious) {
		t.Fatalf("err = %v, want ErrNoPrevious", err)
	}
	if got := readExe(t, in); got != "new-aval-binary" {
		t.Fatalf("binary = %q: a failed rollback must leave the install as it was", got)
	}
}
