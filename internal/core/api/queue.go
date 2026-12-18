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
	EvExit       = "terminal.exit"   // ExitCode: the terminal's program ended, after its last output; never dropped
	EvDiff       = "diff.changed"    // Root: the uncommitted changes of that repository changed; sent to the connections watching it
	EvResync     = "terminal.resync" // Seq: reset the emulator; the terminal's replay starts at Seq
	EvRun        = "run.changed"     // Run, Removed: a run was added, changed state or was removed (`aval run`); never dropped
	EvNotify     = "notify.changed"  // Notify: the notification settings changed (notify.set or a hand edit core adopted); never dropped
	EvDeck       = "deck.progress"   // Name, Step, PDF: a decks.build step started, or done with the PDF written
)

// Events is the name of every event the server pushes, as hello reports them.
func Events() []string {
	return []string{EvOutput, EvAgentState, EvGap, EvModel, EvExit, EvDiff, EvResync, EvUIShown, EvRun, EvNotify, EvDeck}
}

// Event is a line the server pushes to a subscribed client. It has no id.
type Event struct {
	Event    string          `json:"event"`
	Terminal string          `json:"terminal,omitempty"`
	Data     []byte          `json:"data,omitempty"`
	State    string          `json:"state,omitempty"`
	From     string          `json:"from,omitempty"`      // agent.state: the state before State
	At       time.Time       `json:"at,omitzero"`         // agent.state: when the change happened
	SpendUSD *float64        `json:"spend_usd,omitempty"` // agent.state: the agent's session spend, when known
	Kind     string          `json:"kind,omitempty"`      // agent.state: why a blocked agent waits: permission, question or auth
	Msg      string          `json:"msg,omitempty"`       // agent.state: what a blocked agent asks
	Tool     string          `json:"tool,omitempty"`      // agent.state: the tool of an "approve <Tool>: ..." msg
	ExitCode *int            `json:"exit_code,omitempty"` // terminal.exit: a pointer so 0 is sent
	Root     string          `json:"root,omitempty"`      // diff.changed: the repository root
	Dropped  int             `json:"dropped,omitempty"`
	Seq      int64           `json:"seq,omitempty"` // terminal.output, terminal.resync: offset of the first byte
	Change   *model.Event    `json:"change,omitempty"`
	UI       *UIPanel        `json:"ui,omitempty"`
	Run      *RunInfo        `json:"run,omitempty"`     // run.changed: the run as it is now, or as it was when removed
	Removed  bool            `json:"removed,omitempty"` // run.changed: the run file is gone
	Notify   *NotifySettings `json:"notify,omitempty"`  // notify.changed: the settings as notify.get returns them
	Name     string          `json:"name,omitempty"`    // deck.progress: the deck being built
	Step     string          `json:"step,omitempty"`    // deck.progress: validate, render, layout, print or done
	PDF      string          `json:"pdf,omitempty"`     // deck.progress: the PDF written, on done only
}

// SubscribeParams name the terminals whose output and agent states a client
// wants; empty is every terminal. model.changed reaches every subscriber.
type SubscribeParams struct {
	Terminals []string `json:"terminals,omitempty"`
	Replay    bool     `json:"replay,omitempty"` // lossless stream: replay on attach, resync instead of gap
}

// evReplay is a queue marker that never reaches the wire: the writer expands it
// into the terminal's replay buffer, the attach case of a resync.
const evReplay = "terminal.replay"

// QueueMax bounds the events waiting for one client.
const QueueMax = 256

// queue holds the events waiting for one client. push never blocks: a full
// queue drops its oldest terminal.output into a terminal.gap marker that
// stands where the dropped outputs stood, so the order per terminal holds. A lossless
// queue (a replay subscriber) uses a terminal.resync marker instead of a gap.
// agent.state, model.changed and gaps are never dropped; a full queue with
// nothing left to drop refuses the event and the client is closed.
type queue struct {
	mu     sync.Mutex
	events []Event
	// lossless marks a replay subscriber: it gets a resync, never a gap.
	lossless bool
	ready    chan struct{} // signalled on each push; one signal is enough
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
			if j, ok := last[e.Terminal]; ok && q.marks(q.events[j]) {
				q.events[j].Dropped++
				q.events = append(q.events[:i], q.events[i+1:]...)
				return true
			}
			q.events[i] = q.marker(e.Terminal)
		}
		last[e.Terminal] = i
	}
	return false
}

// marker stands for the outputs of terminal t that were dropped: a gap, or for
// a lossless queue a resync that makes the writer send the replay buffer.
func (q *queue) marker(t string) Event {
	if q.lossless {
		return Event{Event: EvResync, Terminal: t, Dropped: 1}
	}
	return Event{Event: EvGap, Terminal: t, Dropped: 1}
}

// marks reports whether e is a marker of this queue (a replay marker too).
func (q *queue) marks(e Event) bool {
	return e.Event == q.marker("").Event || e.Event == evReplay
}

// pop takes every waiting event, oldest first.
func (q *queue) pop() []Event {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := q.events
	q.events = nil
	return out
}
