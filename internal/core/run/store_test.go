package run

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestStoreListsOldestFirst(t *testing.T) {
	s := Store{t.TempDir()}
	for i, id := range []string{"b", "a", "c"} {
		if err := s.Claim(Run{ID: id, State: Running, Started: time.Unix(int64(10-i), 0)}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range got {
		ids = append(ids, r.ID)
	}
	if !slices.Equal(ids, []string{"c", "a", "b"}) {
		t.Fatalf("order = %v", ids)
	}
}

func TestStoreClaimIsTheLock(t *testing.T) {
	s := Store{t.TempDir()}
	r := Run{ID: "p-t1", State: Running, Terminal: "t1"}
	if err := s.Claim(r); err != nil {
		t.Fatal(err)
	}
	if err := s.Claim(r); !errors.Is(err, ErrRunning) {
		t.Fatalf("second claim: err = %v, want ErrRunning", err)
	}
	r.State = Blocked // blocked can still retry: still active
	if err := s.Save(r); err != nil {
		t.Fatal(err)
	}
	if err := s.Claim(r); !errors.Is(err, ErrRunning) {
		t.Fatalf("claim over a blocked run: err = %v, want ErrRunning", err)
	}
	r.State = Done
	if err := s.Save(r); err != nil {
		t.Fatal(err)
	}
	if err := s.Claim(Run{ID: "p-t1", State: Preparing}); err != nil {
		t.Fatalf("claim over a done run: %v", err)
	}
	if got, err := (Store{s.Dir}).Load("p-t1"); err != nil || got.State != Preparing {
		t.Fatalf("reloaded = %+v, %v", got, err)
	}
	if _, err := s.Load("nope"); !errors.Is(err, ErrNoRun) {
		t.Fatalf("unknown id: err = %v, want ErrNoRun", err)
	}
}

// A time written in any zone reads back in UTC, so a reload is the same value
// whatever TZ the process runs in.
func TestStoreKeepsTimesInUTC(t *testing.T) {
	s := Store{t.TempDir()}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600))
	if err := s.Claim(Run{ID: "a", State: Running, Started: at}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load("a")
	if err != nil || got.Started.Location() != time.UTC || !got.Started.Equal(at) {
		t.Fatalf("claimed: started %v (%v), %v; want %v in UTC", got.Started, got.Started.Location(), err, at)
	}
	if err := s.Save(Run{ID: "a", State: Done, Started: at}); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Load("a")
	if got.Started.Location() != time.UTC || !got.Started.Equal(at) {
		t.Fatalf("saved: started %v (%v); want %v in UTC", got.Started, got.Started.Location(), at)
	}
}
