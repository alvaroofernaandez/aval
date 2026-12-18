package api

import "encoding/json"

// EvUIShown is the event of a panel shown or shown again: UI holds it.
const EvUIShown = "ui.shown"

// ErrStale answers an answer, or a wait, for a revision of a panel that has
// been shown again since.
var ErrStale = &Error{Code: "stale", Message: "the panel changed since it was shown"}

// UIPanel is a generative UI panel: what an agent asked the person to see.
// Rev starts at 1 and grows each time the panel is shown again.
type UIPanel struct {
	ID      string          `json:"id"`
	Kind    string          `json:"kind"`
	Rev     int             `json:"rev"`
	Payload json.RawMessage `json:"payload"`
	// Terminal is the live terminal of the caller, absent when not known.
	Terminal string `json:"terminal,omitempty"`
}

// ShowParams show a panel. An empty ID makes a new panel; an ID of a panel
// that exists replaces its kind and payload and bumps its revision. Terminal
// is the caller's terminal ($AVAL_TERMINAL); the panel keeps it only while
// that terminal is live.
type ShowParams struct {
	ID       string          `json:"id,omitempty"`
	Kind     string          `json:"kind"`
	Payload  json.RawMessage `json:"payload"`
	Terminal string          `json:"terminal,omitempty"`
}

// ShowResult names the panel and its revision.
type ShowResult struct {
	ID  string `json:"id"`
	Rev int    `json:"rev"`
}

// AnswerParams are the person's answer to revision Rev of panel ID.
type AnswerParams struct {
	ID     string          `json:"id"`
	Rev    int             `json:"rev"`
	Answer json.RawMessage `json:"answer"`
}

// UIWaitParams wait for the answer to revision Rev of panel ID, at most
// TimeoutMS milliseconds (0: no limit).
type UIWaitParams struct {
	ID        string `json:"id"`
	Rev       int    `json:"rev"`
	TimeoutMS int64  `json:"timeout_ms,omitempty"`
}

// UIWaitResult is the answer.
type UIWaitResult struct {
	Answer json.RawMessage `json:"answer"`
}

// UIListItem is a panel in the ui.ls result: Answered says whether its current
// revision has an answer.
type UIListItem struct {
	ID       string          `json:"id"`
	Kind     string          `json:"kind"`
	Rev      int             `json:"rev"`
	Payload  json.RawMessage `json:"payload"`
	Answered bool            `json:"answered"`
	Terminal string          `json:"terminal,omitempty"`
}
