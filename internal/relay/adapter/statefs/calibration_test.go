package statefs

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCalibration_PersistsPerModel(t *testing.T) {
	s := store(t)
	got, err := s.ReadCalibration()
	if err != nil || len(got) != 0 {
		t.Fatalf("no file: got %v, %v; want none and no error", got, err)
	}
	want := map[string]float64{"claude-opus": 1.12, "gpt-5": 0.9}
	if err := s.WriteCalibration(want); err != nil {
		t.Fatal(err)
	}
	got, err = s.ReadCalibration()
	if err != nil || len(got) != 2 || got["claude-opus"] != 1.12 || got["gpt-5"] != 0.9 {
		t.Fatalf("read back %v, %v; want %v", got, err, want)
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(filepath.Join(s.Dir, "calibration.json")); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("calibration.json: %v, %v; want mode 0600", fi, err)
		}
	}
}

func TestCalibration_CorruptFileIsNoCalibration(t *testing.T) {
	s := store(t)
	if err := os.WriteFile(filepath.Join(s.Dir, "calibration.json"), []byte("{torn"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := s.ReadCalibration(); err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v; want none and no error: a torn file never breaks the relay", got, err)
	}
}
