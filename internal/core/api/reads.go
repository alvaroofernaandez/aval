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
	Deck  PlanDeck   `json:"deck"`
}

// RunInfo is one run of the run store: runs.ls lists them and run.changed
// carries one. State is preparing, running, waiting, blocked, done or stopped.
type RunInfo struct {
	ID       string    `json:"id"`
	File     string    `json:"file"`
	Item     string    `json:"item"`
	Title    string    `json:"title,omitempty"`  // the item's text; absent in runs started before it was recorded
	Commit   string    `json:"commit,omitempty"` // the newest commit only the run's branch holds; absent without one
	Path     string    `json:"path"`
	Branch   string    `json:"branch"`
	Terminal string    `json:"terminal"`
	State    string    `json:"state"`
	Started  time.Time `json:"started"`
	Tests    RunTests  `json:"tests,omitzero"` // the agent's last go test, in packages; absent before one
}

// RunTests is how many Go packages of the agent's last test run passed.
type RunTests struct {
	Passed int `json:"passed"`
	Total  int `json:"total"`
}

// The limit of a memory.search result: the default when the request has none
// and the most it may ask for.
const (
	MemoryLimitDefault = 20
	MemoryLimitMax     = 100
)

// MemoryStatus is the answer of memory.status: whether a memory store is
// wired, and its name.
type MemoryStatus struct {
	Backend bool   `json:"backend"`
	Store   string `json:"store,omitempty"`
}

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

// DecksGetParams name one deck of the repository holding Cwd: the spec
// <name>.deck.json in one of the dirs decks.ls scans.
type DecksGetParams struct {
	Cwd  string `json:"cwd"`
	Name string `json:"name"`
}

// DeckDetail is a deck with its slides.
type DeckDetail struct {
	DeckInfo
	Slides []DeckSlide `json:"slides"`
}

// DeckSlide is one slide of a spec, without its speaker note.
type DeckSlide struct {
	Layout  string     `json:"layout"`
	Eyebrow string     `json:"eyebrow,omitempty"`
	Title   string     `json:"title"`
	Lede    string     `json:"lede,omitempty"`
	Items   []DeckItem `json:"items,omitempty"`
}

// DeckItem is a card, a step or a row of a slide.
type DeckItem struct {
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
	Tag   string `json:"tag,omitempty"`
	Tone  string `json:"tone,omitempty"`
}

// DeckProblem is one broken rule of a spec: Slide is 1-based, 0 for the deck
// as a whole.
type DeckProblem struct {
	Slide int    `json:"slide"`
	Text  string `json:"text"`
}

// DeckCheck is the answer of decks.check: every problem, [] for a valid spec.
type DeckCheck struct {
	Problems []DeckProblem `json:"problems"`
}

// DeckBuilt is the answer of decks.build: the PDF written beside the spec.
type DeckBuilt struct {
	PDF string `json:"pdf"`
}

// PlanDeck is the deck of a plan odd/tasks/<slug>.md, the spec
// <slug>.deck.json: State is none without one, stale when the plan changed
// after the spec, else ok.
type PlanDeck struct {
	State  string `json:"state"`
	Slides int    `json:"slides,omitempty"`
}
