package api

import "time"

// AgentInfo is one agent in the agents result: its terminal, its state and
// since when, and its session spend when it is known.
type AgentInfo struct {
	Terminal string    `json:"terminal"`
	State    string    `json:"state"`
	Since    time.Time `json:"since"`
	SpendUSD *float64  `json:"spend_usd,omitempty"`
	Kind     string    `json:"kind,omitempty"` // what the blocked agent waits on, as in agent.state
	Msg      string    `json:"msg,omitempty"`
	Tool     string    `json:"tool,omitempty"`
}

// FocusParams report whether the client's window has the focus. While any
// connected client has it, core sends no notification.
type FocusParams struct {
	Focused bool `json:"focused"`
}
