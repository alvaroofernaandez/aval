package statefs

import (
	"errors"
	"testing"
	"time"
)

func TestCheckpoint_AdoptedOnceFirstWins(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	at := time.Unix(100, 0)
	epoch, err := s.PutCheckpoint("c1", "capsule one", at)
	if err != nil || epoch != 1 {
		t.Fatalf("PutCheckpoint = %d, %v; want 1, nil", epoch, err)
	}
	if e, pending := s.CheckpointState("c1"); e != 1 || !pending {
		t.Fatalf("state = %d, %v; want 1, pending", e, pending)
	}

	h, by, found, err := s.AdoptCheckpoint("c1", "chat-a")
	if err != nil || !found || by != "" || h.Text != "capsule one" || h.Epoch != 1 {
		t.Fatalf("first adopt = %+v, %q, %v, %v", h, by, found, err)
	}
	h, by, found, err = s.AdoptCheckpoint("c1", "chat-b")
	if err != nil || !found || by != "chat-a" || h.Text != "" {
		t.Fatalf("second adopt = %+v, %q, %v, %v; want none adopted by chat-a", h, by, found, err)
	}
	if _, pending := s.CheckpointState("c1"); pending {
		t.Fatal("an adopted handoff is still pending")
	}
}

func TestCheckpoint_NewestEpochWinsAndChainsAreScoped(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	at := time.Unix(100, 0)
	for _, text := range []string{"one", "two"} {
		if _, err := s.PutCheckpoint("c1", text, at); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, found, _ := s.AdoptCheckpoint("other", "x"); found {
		t.Fatal("a chain adopted another chain's handoff")
	}
	h, _, _, _ := s.AdoptCheckpoint("c1", "x")
	if h.Text != "two" || h.Epoch != 2 {
		t.Fatalf("adopted %+v, want the newest (two, epoch 2)", h)
	}
}

func TestCheckpoint_BadChainID(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	if _, err := s.PutCheckpoint("../x", "t", time.Now()); !errors.Is(err, ErrBadSessionID) {
		t.Fatalf("err = %v, want ErrBadSessionID", err)
	}
}
