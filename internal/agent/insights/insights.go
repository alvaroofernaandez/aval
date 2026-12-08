// Package insights turns session transcripts into content-free aggregates:
// complaint signals, tool errors, hook denials, skill use, compactions and
// interruptions. A report holds counters, tool, rule and skill names only; the
// text of a prompt or a response never reaches it.
package insights

// Count is a named counter.
type Count struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// ToolError is the number of failed calls of one tool, by error type.
type ToolError struct {
	Tool  string `json:"tool"`
	Type  string `json:"type"`
	Count int    `json:"count"`
}

// Compactions counts context compactions by trigger.
type Compactions struct {
	Auto   int `json:"auto"`
	Manual int `json:"manual"`
	Other  int `json:"other"`
}

// Scan is what the reader went through.
type Scan struct {
	Files   int `json:"files"`
	Lines   int `json:"lines"`
	Corrupt int `json:"corrupt"`
	Skipped int `json:"skipped"`
}

// Report is the aggregate of a scan. Every list is sorted by count, then name.
type Report struct {
	Scan          Scan        `json:"scan"`
	Complaints    []Count     `json:"complaints"`
	Errors        []ToolError `json:"errors"`
	Denials       []Count     `json:"denials"`
	Skills        []Count     `json:"skills"`
	UnusedSkills  []string    `json:"unused_skills"`
	Compactions   Compactions `json:"compactions"`
	Interruptions int         `json:"interruptions"`
	Ranking       []Finding   `json:"ranking"`
}
