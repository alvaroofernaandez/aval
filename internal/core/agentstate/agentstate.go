// Package agentstate turns the OSC 7501 states an agent reports into explicit
// transitions, orders agents by urgency, and notifies the person when one is
// blocked or done (aval core, for the desktop agent list).
package agentstate

import (
	"slices"
	"strings"
	"sync"
	"time"
)

// Transition is one change of an agent's state.
type Transition struct {
	From string // empty for the first state seen
	To   string
	At   time.Time
}

// Prompt is what a blocked agent asks: Kind is permission, question or auth,
// Msg its text and Tool the tool of an "approve <Tool>: ..." Msg.
type Prompt struct {
	Kind, Msg, Tool string
}

// ToolOf returns the word after "approve " and before ":" in msg, empty when
// msg has another shape. Hypothesis: only Claude Code's wording is observed.
func ToolOf(msg string) string {
	rest, ok := strings.CutPrefix(msg, "approve ")
	if !ok {
		return ""
	}
	tool, _, ok := strings.Cut(rest, ":")
	if !ok || strings.ContainsAny(tool, " \t") {
		return ""
	}
	return tool
}

// Agent is an agent's current state and since when, with the prompt it
// reported with that state.
type Agent struct {
	ID    string
	State string
	Since time.Time
	Prompt
}

// rank is the urgency of a state, lowest first; an unknown state is last.
var rank = map[string]int{"blocked": 0, "error": 1, "done": 2, "working": 3, "idle": 4}

func urgency(state string) int {
	if r, ok := rank[state]; ok {
		return r
	}
	return len(rank)
}

// Tracker remembers the state of each agent. It is safe for concurrent use.
type Tracker struct {
	mu     sync.Mutex
	agents map[string]Agent
}

// NewTracker returns an empty tracker.
func NewTracker() *Tracker { return &Tracker{agents: map[string]Agent{}} }

// Record notes that agent id is now in state at at, and returns the change.
func (t *Tracker) Record(id, state string, at time.Time) Transition {
	t.mu.Lock()
	defer t.mu.Unlock()
	from := t.agents[id].State
	t.agents[id] = Agent{ID: id, State: state, Since: at}
	return Transition{From: from, To: state, At: at}
}

// Ask notes the prompt the agent reported with its current state; the next
// Record clears it. An unknown agent is ignored.
func (t *Tracker) Ask(id string, p Prompt) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if a, ok := t.agents[id]; ok {
		p.Tool = ToolOf(p.Msg)
		a.Prompt = p
		t.agents[id] = a
	}
}

// Forget drops agent id, once its terminal has exited.
func (t *Tracker) Forget(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.agents, id)
}

// Order lists the agents by urgency: blocked, error, done, working, idle; in
// the same state, the one that has been there longest first, then by id.
func (t *Tracker) Order() []Agent {
	t.mu.Lock()
	out := make([]Agent, 0, len(t.agents))
	for _, a := range t.agents {
		out = append(out, a)
	}
	t.mu.Unlock()
	slices.SortFunc(out, func(a, b Agent) int {
		if c := urgency(a.State) - urgency(b.State); c != 0 {
			return c
		}
		if c := a.Since.Compare(b.Since); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}
