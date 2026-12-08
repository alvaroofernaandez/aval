// Package transcript streams Claude Code session transcripts (JSONL) as
// normalized events. It is the reader behind aval insights and the one later
// readers (history search, proposals) reuse: it never keeps more than one line
// and one event in memory, skips what it cannot read and counts it.
package transcript

import "time"

const (
	// MaxLine is the longest line parsed; a longer one (an embedded image or
	// request blob) is skipped and counted.
	MaxLine = 8 << 20
	// MaxText caps the text kept per prompt and per tool result.
	MaxText = 2048
)

// Event is one transcript line reduced to what readers need. Text and result
// text are raw content: a consumer that reports must aggregate it, never emit it.
type Event struct {
	Time    time.Time
	Project string // directory name under the root, "" for a file at the root
	Session string // file name without .jsonl
	Cwd     string // working directory the line was written from, "" when absent
	Role    string // "user", "assistant", "system", "attachment"
	// Text is what the person typed (user events only), capped at MaxText.
	Text        string
	ToolUses    []ToolUse
	ToolResults []ToolResult
	// Compaction is the trigger ("auto", "manual") of a compact boundary.
	Compaction string
	// HookBlock is "<event>:<name>" of a hook that blocked with an error.
	HookBlock string
}

// ToolUse is a tool call of an assistant message. Skill is the skill name of
// a Skill call.
type ToolUse struct{ ID, Name, Skill, Target string }

// ToolResult is the outcome of a tool call; Text is capped at MaxText.
type ToolResult struct {
	ID      string
	IsError bool
	Text    string
}

// Options narrow a scan. The zero value reads everything.
type Options struct {
	Since   time.Time // events and files older than this are skipped
	Project string    // substring of the project directory name
}

// Stats describe what a scan read.
type Stats struct {
	Files   int
	Lines   int
	Corrupt int // lines that were not a whole JSON object, skipped
	Skipped int // lines over MaxLine, skipped
}
