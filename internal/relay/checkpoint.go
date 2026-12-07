package relay

import (
	"strings"
	"time"
)

// Checkpoint is what a model that cannot be relayed from outside writes down
// when a relay is due (tier T3): what to do next and what the next chat must
// not relearn.
type Checkpoint struct {
	Objective     string   `json:"objective,omitempty"`
	NextStep      string   `json:"next_step,omitempty"`
	Decisions     []string `json:"decisions,omitempty"`
	Pitfalls      []string `json:"pitfalls,omitempty"`
	DeadEnds      []string `json:"dead_ends,omitempty"`
	OpenQuestions []string `json:"open_questions,omitempty"`
}

// Note is the checkpoint as the capsule's note: the next step first, then one
// list per non-empty field.
func (c Checkpoint) Note() string {
	var parts []string
	if c.NextStep != "" {
		parts = append(parts, "Next step: "+c.NextStep)
	}
	for _, l := range []struct {
		label string
		items []string
	}{{"Decisions", c.Decisions}, {"Pitfalls", c.Pitfalls}, {"Dead ends", c.DeadEnds}, {"Open questions", c.OpenQuestions}} {
		if len(l.items) > 0 {
			parts = append(parts, l.label+":\n- "+strings.Join(l.items, "\n- "))
		}
	}
	return strings.Join(parts, "\n")
}

// Handoff is a capsule left for the next chat of a chain, in the order the
// chain wrote them (Epoch counts from 1).
type Handoff struct {
	Epoch int       `json:"epoch"`
	Text  string    `json:"text"`
	At    time.Time `json:"at"`
}

// Generic is the capability vector of a runtime aval has no profile for:
// everything it can do is the MCP server it loaded and the rules file it
// reads, so it is T3 when MCP is configured and T4 otherwise.
func Generic(mcp bool) Capabilities {
	return Capabilities{MCP: mcp, Rules: mcp}
}
