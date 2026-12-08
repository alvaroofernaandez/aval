package statefs

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestNote_StoredPerEpoch(t *testing.T) {
	s := store(t)
	if _, ok := s.ReadNote("relay-a"); ok {
		t.Fatal("no note stored yet")
	}
	at := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	a := Note{Epoch: "relay-a", Text: "next: run the tests", TokensAt: 120_000, At: at}
	b := Note{Epoch: "relay-b", Text: "next: open the PR", TokensAt: 130_000, At: at}
	for _, n := range []Note{a, b} {
		if err := s.PutNote(n); err != nil {
			t.Fatal(err)
		}
	}
	got, ok := s.ReadNote("relay-a")
	if !ok || got.Text != a.Text || got.TokensAt != a.TokensAt || !got.At.Equal(at) {
		t.Fatalf("epoch a: got %+v, %v; want %+v: the second epoch must not replace the first", got, ok, a)
	}
	if got, _ := s.ReadNote("relay-b"); got.Text != b.Text {
		t.Fatalf("epoch b: got %+v", got)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(filepath.Join(s.Dir, "notes", "relay-a.json"))
		if err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("note file: %v, %v; want mode 0600", fi, err)
		}
	}
}

func TestNote_UnsafeEpochIsRefused(t *testing.T) {
	s := store(t)
	err := s.PutNote(Note{Epoch: "../escape", Text: "x"})
	if !errors.Is(err, ErrBadSessionID) {
		t.Fatalf("got %v, want ErrBadSessionID", err)
	}
	if _, ok := s.ReadNote("../escape"); ok {
		t.Fatal("an unsafe epoch must read nothing")
	}
}
