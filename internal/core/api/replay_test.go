//go:build unix

package api_test

import (
	"bytes"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

// screen is what a client emulator sees: it applies the events of one
// terminal and fails the test on any hole or duplicate in the sequence.
type screen struct {
	t       *testing.T
	data    []byte
	next    int64
	resyncs int
	gaps    int
}

func (s *screen) apply(e api.Event) {
	s.t.Helper()
	switch e.Event {
	case api.EvResync:
		s.data, s.next = nil, e.Seq
		s.resyncs++
	case api.EvGap:
		s.gaps++
	case api.EvOutput:
		if e.Seq != s.next {
			s.t.Fatalf("output at seq %d, want %d: a hole or a duplicate", e.Seq, s.next)
		}
		s.data = append(s.data, e.Data...)
		s.next += int64(len(e.Data))
	}
}

// feed applies the events of terminal t1 until stop matches an event.
func (s *screen) feed(c *client.Conn, stop func(api.Event) bool) {
	s.t.Helper()
	for {
		e, err := c.Next()
		if err != nil {
			s.t.Fatalf("next event: %v", err)
		}
		if e.Terminal == "t1" {
			s.apply(e)
		}
		if stop(e) {
			return
		}
	}
}

func TestAReplaySubscriberGetsTheReplayThenLiveBytesWithoutAGap(t *testing.T) {
	var fs fakes
	sock := start(t, api.Options{Spawn: fs.spawn})
	run(t, dial(t, sock), "claude")
	k := fs.term(0).sink
	k.Output([]byte("one "))
	k.Output([]byte("two "))
	sub := dial(t, sock)
	if err := sub.SubscribeReplay(); err != nil {
		t.Fatal(err)
	}
	k.Output([]byte("three"))
	fs.term(0).exit(0)
	s := &screen{t: t}
	s.feed(sub, exitedEvent)
	if got := string(s.data); got != "one two three" {
		t.Errorf("the client saw %q, want the replay then the live bytes", got)
	}
	if s.resyncs != 0 {
		t.Errorf("%d resyncs on a plain attach", s.resyncs)
	}
}

func TestTheReplayBufferKeepsOnlyReplayMaxBytes(t *testing.T) {
	var fs fakes
	sock := start(t, api.Options{Spawn: fs.spawn, ReplayMax: 8})
	run(t, dial(t, sock), "claude")
	fs.term(0).sink.Output([]byte("0123456789"))
	sub := dial(t, sock)
	if err := sub.SubscribeReplay(); err != nil {
		t.Fatal(err)
	}
	fs.term(0).exit(0)
	s := &screen{t: t, next: 2}
	s.feed(sub, exitedEvent)
	if got := string(s.data); got != "23456789" {
		t.Errorf("replay %q, want the last 8 bytes", got)
	}
}

func TestAReplaySubscriberOfAnExitedTerminalGetsItsTail(t *testing.T) {
	var fs fakes
	sock := start(t, api.Options{Spawn: fs.spawn})
	c := dial(t, sock)
	run(t, c, "claude")
	fs.term(0).sink.Output([]byte("bye"))
	fs.term(0).exit(0)
	sub := dial(t, sock)
	if err := sub.SubscribeReplay(); err != nil {
		t.Fatal(err)
	}
	s := &screen{t: t}
	s.feed(sub, func(e api.Event) bool { return e.Event == api.EvOutput })
	if string(s.data) != "bye" {
		t.Errorf("replay of an exited terminal %q, want its tail", s.data)
	}
}

// TestASlowReplaySubscriberNeverSeesAHoleWithoutAResync is the load test: the
// terminal prints 64 MiB, what `yes` produces in well under 10 s, while the
// client reads nothing; then it reads. Nothing here waits on a clock.
func TestASlowReplaySubscriberNeverSeesAHoleWithoutAResync(t *testing.T) {
	var fs fakes
	sock := start(t, api.Options{Spawn: fs.spawn})
	slow := dial(t, sock)
	if err := slow.SubscribeReplay("t1"); err != nil {
		t.Fatal(err)
	}
	run(t, dial(t, sock), "yes")
	k := fs.term(0).sink
	chunk := bytes.Repeat([]byte("y\n"), 2048)
	const chunks = 16384
	for range chunks {
		k.Output(chunk)
	}
	fs.term(0).exit(0)
	s := &screen{t: t}
	s.feed(slow, exitedEvent)
	total := int64(chunks * len(chunk))
	if s.next != total {
		t.Errorf("the client ended at byte %d, want %d", s.next, total)
	}
	if s.resyncs == 0 {
		t.Error("no resync: the load never filled the client's queue")
	}
	if s.gaps != 0 {
		t.Errorf("%d terminal.gap events for a replay subscriber", s.gaps)
	}
	if !bytes.Equal(s.data, bytes.Repeat([]byte("y\n"), len(s.data)/2)) {
		t.Error("the emulator's bytes are not the terminal's tail")
	}
}
