package secrets

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestUsageLogAppendsNewestLastAndKeepsTheLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "secrets.log")
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	for i, n := range []string{"A", "B", "C"} {
		if err := AppendUse(path, Use{Time: at.Add(time.Duration(i) * time.Minute), Session: "s", Command: "gh", Names: []string{n}}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ReadUses(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !slices.Equal(got[0].Names, []string{"B"}) || !slices.Equal(got[1].Names, []string{"C"}) || !got[1].Time.Equal(at.Add(2*time.Minute)) {
		t.Errorf("ReadUses(2) = %+v, want B then C", got)
	}
	if runtime.GOOS == "windows" {
		return
	}
	for p, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != want {
			t.Errorf("%s: mode %v, want %v", p, fi.Mode().Perm(), want)
		}
	}
}

// A log left with wider permissions is tightened on the next write.
func TestUsageLogTightensAWideFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes do not apply on Windows")
	}
	path := filepath.Join(t.TempDir(), "secrets.log")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := AppendUse(path, Use{Command: "gh", Names: []string{"A"}}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v after a write, want 0600", fi.Mode().Perm())
	}
}

func TestUsageLogMissingIsEmpty(t *testing.T) {
	got, err := ReadUses(filepath.Join(t.TempDir(), "none.log"), 50)
	if err != nil || len(got) != 0 {
		t.Errorf("ReadUses(missing) = %v, %v; want nothing", got, err)
	}
}
