package api

import (
	"sync"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/model"
)

// The events a subscribed client receives.
const (
	EvOutput     = "terminal.output" // Data: bytes the terminal printed
	EvAgentState = "agent.state"     // State, From, At, SpendUSD: the agent's change of state in the terminal
	EvGap        = "terminal.gap"    // Dropped: outputs of the terminal lost here to backpressure
	EvModel      = "model.changed"   // Change: the model event applied
)

// Event is a line the server pushes to a subscribed client. It has no id.
type Event struct {
	Event    string       `json:"event"`
	Terminal string       `json:"terminal,omitempty"`
	Data     []byte       `json:"data,omitempty"`
	State    string       `json:"state,omitempty"`
	From     string       `json:"from,omitempty"`      // agent.state: the state before State
	At       time.Time    `json:"at,omitzero"`         // agent.state: when the change happened
	SpendUSD *float64     `json:"spend_usd,omitempty"` // agent.state: the agent's session spend, when known
	Dropped  int          `json:"dropped,omitempty"`
	Change   *model.Event `json:"change,omitempty"`
	UI       *UIPanel     `json:"ui,omitempty"`
}

// SubscribeParams name the terminals whose output and agent states a client
// wants; empty is every terminal. model.changed reaches every subscriber.
type SubscribeParams struct {
	Terminals []string `json:"terminals,omitempty"`
}

// QueueMax bounds the events waiting for one client.
const QueueMax = 256

// queue holds the events waiting for one client. push never blocks: a full
// queue drops its oldest terminal.output into a terminal.gap marker that
// stands where the dropped outputs stood, so the order per terminal holds.
// agent.state, model.changed and gaps are never dropped; a full queue with
// nothing left to drop refuses the event and the client is closed.
type queue struct {
	mu     sync.Mutex
	events []Event
	ready  chan struct{} // signalled on each push; one signal is enough
}

func newQueue() *queue { return &queue{ready: make(chan struct{}, 1)} }

// push adds e, or returns false when the queue is full of events it may not drop.
func (q *queue) push(e Event) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.events) >= QueueMax && !q.drop() {
		return false
	}
	q.events = append(q.events, e)
	select {
	case q.ready <- struct{}{}:
	default:
	}
	return true
}

// drop frees one slot. Walking from the oldest event, each terminal.output
// becomes a gap of one, and the first one that directly follows a gap of the
// same terminal (no other event of that terminal between) is merged into it.
func (q *queue) drop() bool {
	last := map[string]int{} // each terminal's latest event so far
	for i, e := range q.events {
		if e.Event == EvOutput {
			if j, ok := last[e.Terminal]; ok && q.events[j].Event == EvGap {
				q.events[j].Dropped++
				q.events = append(q.events[:i], q.events[i+1:]...)
				return true
			}
			q.events[i] = Event{Event: EvGap, Terminal: e.Terminal, Dropped: 1}
		}
		last[e.Terminal] = i
	}
	return false
}

// pop takes every waiting event, oldest first.
func (q *queue) pop() []Event {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := q.events
	q.events = nil
	return out
}
