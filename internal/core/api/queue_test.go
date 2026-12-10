package api

import (
	"fmt"
	"testing"
)

func out(term, data string) Event { return Event{Event: EvOutput, Terminal: term, Data: []byte(data)} }

func TestAFullQueueDropsTheOldestOutputAndNeverAState(t *testing.T) {
	q := newQueue()
	var pushed []Event
	for i := range QueueMax + 100 {
		e := out("t1", fmt.Sprint(i))
		if i%50 == 0 {
			e = Event{Event: EvAgentState, Terminal: "t1", State: fmt.Sprint(i)}
		}
		pushed = append(pushed, e)
		if !q.push(e) {
			t.Fatalf("push %d refused with outputs still in the queue", i)
		}
	}
	got := q.pop()
	if len(got) > QueueMax {
		t.Errorf("%d events waiting, want at most %d", len(got), QueueMax)
	}
	// Replay got against pushed: a gap stands for exactly that many outputs,
	// everything else comes in the order pushed.
	i := 0
	for _, e := range got {
		if e.Event == EvGap {
			for range e.Dropped {
				if pushed[i].Event != EvOutput {
					t.Fatalf("gap at %d covers a %s", i, pushed[i].Event)
				}
				i++
			}
			continue
		}
		if i >= len(pushed) || e.Event != pushed[i].Event || string(e.Data) != string(pushed[i].Data) || e.State != pushed[i].State {
			t.Fatalf("event %+v out of order at %d", e, i)
		}
		i++
	}
	if i != len(pushed) {
		t.Errorf("replayed %d of %d events", i, len(pushed))
	}
	if got[0].Event != EvAgentState || got[1].Event != EvGap {
		t.Errorf("first events %s, %s: want the oldest state kept, then the gap of the dropped outputs", got[0].Event, got[1].Event)
	}
}

func TestAQueueOfStatesOnlyRefusesTheNextEvent(t *testing.T) {
	q := newQueue()
	for i := range QueueMax {
		if !q.push(Event{Event: EvAgentState, Terminal: "t1", State: fmt.Sprint(i)}) {
			t.Fatalf("push %d refused below the bound", i)
		}
	}
	if q.push(Event{Event: EvAgentState, Terminal: "t1"}) {
		t.Error("a queue full of states took one more: it must refuse, never drop a state")
	}
}

func TestAFullQueueNeverDropsARunChanged(t *testing.T) {
	q := newQueue()
	run := &RunInfo{ID: "a", State: "running"}
	for i := range QueueMax + 50 {
		e := out("t1", fmt.Sprint(i))
		if i == QueueMax/2 {
			e = Event{Event: EvRun, Run: run}
		}
		if !q.push(e) {
			t.Fatalf("push %d refused with outputs left to drop", i)
		}
	}
	kept := 0
	for _, e := range q.pop() {
		if e.Event == EvRun && e.Run == run {
			kept++
		}
	}
	if kept != 1 {
		t.Errorf("run.changed kept %d times, want exactly once: only terminal.output may be dropped", kept)
	}
}

func TestAFullQueueNeverDropsATerminalExit(t *testing.T) {
	q := newQueue()
	code := 3
	for i := range QueueMax + 50 {
		e := out("t1", fmt.Sprint(i))
		if i == QueueMax/2 {
			e = Event{Event: EvExit, Terminal: "t1", ExitCode: &code}
		}
		if !q.push(e) {
			t.Fatalf("push %d refused with outputs still in the queue", i)
		}
	}
	exits := 0
	for _, e := range q.pop() {
		if e.Event == EvExit && *e.ExitCode == 3 {
			exits++
		}
	}
	if exits != 1 {
		t.Errorf("%d terminal.exit left, want the one pushed", exits)
	}
}
