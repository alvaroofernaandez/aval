//go:build unix

package api_test

import (
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/agentstate"
	"github.com/alvaroofernaandez/aval/internal/core/api"
)

var agentAt = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)

func stateEvent(e api.Event) bool { return e.Event == api.EvAgentState }

func TestAgentStateCarriesTransitionTimeAndSpend(t *testing.T) {
	var fs fakes
	spend := func(cwd string, since time.Time) (float64, bool) {
		if cwd != "/work" || !since.Equal(agentAt) {
			t.Errorf("Spend(%q, %v), want the terminal's cwd and start", cwd, since)
		}
		return 0.42, true
	}
	sock := start(t, api.Options{Spawn: fs.spawn, Spend: spend, Now: func() time.Time { return agentAt }})
	sub := dial(t, sock)
	if err := sub.Subscribe(); err != nil {
		t.Fatal(err)
	}
	var r api.RunResult
	if err := dial(t, sock).Call("run", api.RunParams{Command: []string{"claude"}, Cwd: "/work"}, &r); err != nil {
		t.Fatal(err)
	}
	fs.term(0).sink.AgentState("working", api.Prompt{})
	fs.term(0).sink.AgentState("blocked", api.Prompt{})
	n := 0
	got := until(t, sub, func(e api.Event) bool {
		if stateEvent(e) {
			n++
		}
		return n == 2
	})
	cost := 0.42
	want := []api.Event{
		{Event: api.EvAgentState, Terminal: "t1", State: "working", At: agentAt, SpendUSD: &cost},
		{Event: api.EvAgentState, Terminal: "t1", From: "working", State: "blocked", At: agentAt, SpendUSD: &cost},
	}
	var states []api.Event
	for _, e := range got {
		if stateEvent(e) {
			states = append(states, e)
		}
	}
	if !reflect.DeepEqual(states, want) {
		t.Errorf("agent.state events:\n got %+v\nwant %+v", states, want)
	}
}

func TestAgentsListsTheBlockedAgentFirst(t *testing.T) {
	var fs fakes
	sock := start(t, api.Options{
		Spawn: fs.spawn, Now: func() time.Time { return agentAt },
		Spend: func(string, time.Time) (float64, bool) { return 1.5, true },
	})
	c := dial(t, sock)
	sub := dial(t, sock)
	if err := sub.Subscribe(); err != nil {
		t.Fatal(err)
	}
	run(t, c, "claude")
	run(t, c, "claude")
	fs.term(0).sink.AgentState("working", api.Prompt{})
	fs.term(1).sink.AgentState("working", api.Prompt{})
	fs.term(1).sink.AgentState("blocked", api.Prompt{})
	n := 0
	until(t, sub, func(e api.Event) bool {
		if stateEvent(e) {
			n++
		}
		return n == 3
	})
	var got []api.AgentInfo
	if err := c.Call("agents", nil, &got); err != nil {
		t.Fatal(err)
	}
	cost := 1.5
	want := []api.AgentInfo{
		{Terminal: "t2", State: "blocked", Since: agentAt, SpendUSD: &cost},
		{Terminal: "t1", State: "working", Since: agentAt, SpendUSD: &cost},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("agents:\n got %+v\nwant %+v", got, want)
	}
}

type notices struct {
	mu    sync.Mutex
	texts []string
}

func (n *notices) Notify(text string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.texts = append(n.texts, text)
	return nil
}

func (n *notices) count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.texts)
}

// blockOnce runs one agent to blocked and waits until core has handled it.
func blockOnce(t *testing.T, fs *fakes, sub interface{ Next() (api.Event, error) }, i int) {
	t.Helper()
	fs.term(i).sink.AgentState("working", api.Prompt{})
	fs.term(i).sink.AgentState("blocked", api.Prompt{})
	for n := 0; n < 2; {
		e, err := sub.Next()
		if err != nil {
			t.Fatal(err)
		}
		if stateEvent(e) {
			n++
		}
	}
}

func TestNotifiesOnlyWhenNoClientWindowIsFocused(t *testing.T) {
	var fs fakes
	var n notices
	d := &agentstate.Dispatcher{Notifier: &n, Config: agentstate.DefaultConfig()}
	closed := make(chan struct{}, 4)
	sock := start(t, api.WithConnClosed(api.Options{Spawn: fs.spawn, Notify: d}, func() { closed <- struct{}{} }))
	sub := dial(t, sock)
	if err := sub.Subscribe(); err != nil {
		t.Fatal(err)
	}
	ui := dial(t, sock)
	run(t, dial(t, sock), "claude")
	run(t, dial(t, sock), "claude")
	run(t, dial(t, sock), "claude")

	if err := ui.Call("focus", api.FocusParams{Focused: true}, nil); err != nil {
		t.Fatal(err)
	}
	blockOnce(t, &fs, sub, 0)
	d.Wait()
	if n.count() != 0 {
		t.Fatalf("notified while a window was focused: %q", n.texts)
	}

	if err := ui.Call("focus", api.FocusParams{Focused: false}, nil); err != nil {
		t.Fatal(err)
	}
	blockOnce(t, &fs, sub, 1)
	d.Wait()
	if n.count() != 1 {
		t.Fatalf("notifications after the focus was lost: %q, want 1", n.texts)
	}

	// A client that hangs up while focused no longer holds the focus.
	if err := ui.Call("focus", api.FocusParams{Focused: true}, nil); err != nil {
		t.Fatal(err)
	}
	ui.Close()
	<-closed
	blockOnce(t, &fs, sub, 2)
	d.Wait()
	if n.count() != 2 {
		t.Errorf("notifications after the focused client left: %q, want 2", n.texts)
	}
}
