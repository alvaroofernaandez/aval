package api

import "time"

// DecksLsParams ask for the decks of the repository holding Cwd.
type DecksLsParams struct {
	Cwd string `json:"cwd"`
}

// DeckInfo is one *.deck.json spec. PDF is nil when it was never built; Stale
// is true when the spec changed after the PDF was built.
type DeckInfo struct {
	Name  string  `json:"name"`
	Spec  string  `json:"spec"`
	PDF   *string `json:"pdf"`
	Stale bool    `json:"stale"`
	Built string  `json:"built,omitempty"` // the PDF's modification time, RFC 3339; absent without a PDF
}

// PlanLsParams ask for the plans of the repository holding Cwd.
type PlanLsParams struct {
	Cwd string `json:"cwd"`
}

// PlanItem is one task item of a plan file, as `aval run --task` reads it.
type PlanItem struct {
	ID   string `json:"id"`
	Done bool   `json:"done"`
	Text string `json:"text"`
}

// PlanInfo is one odd/tasks file with its items.
type PlanInfo struct {
	File  string     `json:"file"`
	Items []PlanItem `json:"items"`
}

// RunInfo is one run of the run store: runs.ls lists them and run.changed
// carries one. State is preparing, running, waiting, blocked, done or stopped.
type RunInfo struct {
	ID       string    `json:"id"`
	File     string    `json:"file"`
	Item     string    `json:"item"`
	Path     string    `json:"path"`
	Branch   string    `json:"branch"`
	Terminal string    `json:"terminal"`
	State    string    `json:"state"`
	Started  time.Time `json:"started"`
}

// The limit of a memory.search result: the default when the request has none
// and the most it may ask for.
const (
	MemoryLimitDefault = 20
	MemoryLimitMax     = 100
)

// MemorySearchParams are the request of memory.search. In a call to
// Options.Memory the Limit is already between 1 and MemoryLimitMax.
type MemorySearchParams struct {
	Query   string `json:"query"`
	Project string `json:"project,omitempty"`
	Type    string `json:"type,omitempty"`
	Limit   int    `json:"limit,omitempty"`
}

// MemoryHit is one observation of a memory.search result. CreatedAt is RFC
// 3339 and absent when the store does not know it.
type MemoryHit struct {
	ID        string `json:"id"`
	Project   string `json:"project"`
	Type      string `json:"type"`
	Scope     string `json:"scope"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	TopicKey  string `json:"topic_key,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}
