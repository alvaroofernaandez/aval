//go:build unix

package api_test

import (
	"bufio"
	"bytes"
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
	"github.com/alvaroofernaandez/aval/internal/core/model"
)

// until reads events from c until one matches stop and returns those of
// terminal t1, gaps folded away.
func until(t *testing.T, c *client.Conn, stop func(api.Event) bool) []api.Event {
	t.Helper()
	var got []api.Event
	for {
		e, err := c.Next()
		if err != nil {
			t.Fatalf("next event: %v", err)
		}
		if e.Terminal == "t1" && e.Event != api.EvGap {
			got = append(got, e)
		}
		if stop(e) {
			return got
		}
	}
}

func exitedEvent(e api.Event) bool {
	return e.Event == api.EvModel && e.Change.State == model.Exited
}

func TestEventsArriveInOrderPerTerminal(t *testing.T) {
	var fs fakes
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	sock := start(t, api.Options{Spawn: fs.spawn, Now: func() time.Time { return at }})
	sub := dial(t, sock)
	if err := sub.Subscribe(); err != nil {
		t.Fatal(err)
	}
	run(t, dial(t, sock), "claude")
	k := fs.term(0).sink
	k.Output([]byte("a"))
	k.AgentState("working", api.Prompt{})
	k.Output([]byte("b"))
	fs.term(0).exit(0)
	want := []api.Event{
		{Event: api.EvOutput, Terminal: "t1", Data: []byte("a")},
		{Event: api.EvAgentState, Terminal: "t1", State: "working", At: at},
		{Event: api.EvOutput, Terminal: "t1", Seq: 1, Data: []byte("b")},
	}
	if got := until(t, sub, exitedEvent); !reflect.DeepEqual(got, want) {
		t.Errorf("events of t1:\n got %+v\nwant %+v", got, want)
	}
}

func TestASubscriptionToOtherTerminalsGetsNoOutput(t *testing.T) {
	var fs fakes
	sock := start(t, api.Options{Spawn: fs.spawn})
	sub := dial(t, sock)
	if err := sub.Subscribe("t2"); err != nil {
		t.Fatal(err)
	}
	run(t, dial(t, sock), "claude")
	fs.term(0).sink.Output([]byte("a"))
	fs.term(0).exit(0)
	if got := until(t, sub, exitedEvent); len(got) != 0 {
		t.Errorf("a subscriber of t2 got %+v", got)
	}
}

func TestAClientThatNeverReadsDoesNotBlockTheCore(t *testing.T) {
	var fs fakes
	sock := start(t, api.Options{Spawn: fs.spawn})
	stuck, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer stuck.Close()
	r := bufio.NewScanner(stuck)
	for _, l := range []string{`{"id":1,"method":"hello","params":{"version":1}}`, `{"id":2,"method":"subscribe"}`} {
		if _, err := stuck.Write([]byte(l + "\n")); err != nil || !r.Scan() {
			t.Fatalf("%s: %v", l, err)
		}
	}
	reader := dial(t, sock)
	if err := reader.Subscribe("t1"); err != nil {
		t.Fatal(err)
	}
	c := dial(t, sock)
	run(t, c, "yes")

	done := make(chan struct{})
	go func() { // 16 MiB: far past the socket buffers and both queues
		chunk := bytes.Repeat([]byte("y"), 4096)
		for range 4096 {
			fs.term(0).sink.Output(chunk)
		}
		fs.term(0).sink.AgentState("idle", api.Prompt{})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the core blocked on a client that never reads")
	}
	if got := ls(t, c); len(got) != 1 || got[0].State != "alive" {
		t.Errorf("ls after the burst: %+v", got)
	}
	got := until(t, reader, func(e api.Event) bool { return e.Event == api.EvAgentState })
	if last := got[len(got)-1]; last.State != "idle" {
		t.Errorf("the reading client's last event %+v, want agent.state idle", last)
	}
}
