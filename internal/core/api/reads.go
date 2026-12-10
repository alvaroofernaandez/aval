package api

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
