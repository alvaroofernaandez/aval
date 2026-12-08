package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUpdateCreatesTheIndexAndSurvivesItsDeletion(t *testing.T) {
	roots := []Root{{Name: "r", FS: corpus()}}
	path := filepath.Join(t.TempDir(), "aval", "history.idx")
	idx, st, err := Update(roots, path)
	if err != nil || st.Scanned != 3 || len(idx.Sessions) != 3 {
		t.Fatalf("first: err=%v stats=%+v sessions=%d", err, st, len(idx.Sessions))
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("index not written: %v", err)
	}
	if got := Load(path); len(got.Sessions) != 3 {
		t.Errorf("loaded %d sessions", len(got.Sessions))
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	idx, st, err = Update(roots, path)
	if err != nil || st.Scanned != 3 || len(idx.Sessions) != 3 {
		t.Errorf("after deletion: err=%v stats=%+v sessions=%d", err, st, len(idx.Sessions))
	}
}

func TestUpdateRebuildsACorruptIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.idx")
	if err := os.WriteFile(path, []byte(`{"version":1,"sessions":[{"key":`), 0o600); err != nil {
		t.Fatal(err)
	}
	idx, st, err := Update([]Root{{Name: "r", FS: corpus()}}, path)
	if err != nil || st.Scanned != 3 || len(idx.Sessions) != 3 {
		t.Errorf("err=%v stats=%+v sessions=%d", err, st, len(idx.Sessions))
	}
}

func TestUpdateLeavesAnUnchangedIndexUntouched(t *testing.T) {
	roots := []Root{{Name: "r", FS: corpus()}}
	path := filepath.Join(t.TempDir(), "history.idx")
	if _, _, err := Update(roots, path); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if _, st, err := Update(roots, path); err != nil || st.Scanned != 0 || st.Kept != 3 {
		t.Fatalf("err=%v stats=%+v", err, st)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Errorf("an unchanged index was rewritten: %v", info.ModTime())
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("index mode %v, want 0600", info.Mode().Perm())
	}
}
