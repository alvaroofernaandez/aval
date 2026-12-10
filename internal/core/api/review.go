package api

// The errors of the review methods.
var (
	ErrAgentBusy = &Error{Code: "agent_busy", Message: "the agent is working or waiting on a prompt"}
	ErrAmbiguous = &Error{Code: "ambiguous", Message: "several agents could take the comments; name one"}
)

// ReviewDiffParams read the uncommitted diff of the repository holding Cwd:
// the file list, or with Path that one file and its rows.
type ReviewDiffParams struct {
	Cwd  string `json:"cwd"`
	Path string `json:"path,omitempty"`
}

// ReviewLsParams list the comments of the repository holding Cwd on its
// current branch. Machine tells apart repositories of the same path on
// different machines; the empty string is this one.
type ReviewLsParams struct {
	Cwd     string `json:"cwd"`
	Machine string `json:"machine,omitempty"`
}

// ReviewAddParams add a comment on a line: Side is "old" for a removed line,
// "new" for any other, Line its number on that side and Code its text.
type ReviewAddParams struct {
	Cwd     string `json:"cwd"`
	Machine string `json:"machine,omitempty"`
	Path    string `json:"path"`
	Side    string `json:"side"`
	Line    int    `json:"line"`
	Code    string `json:"code"`
	Text    string `json:"text"`
}

// ReviewEditParams change the text of comment ID.
type ReviewEditParams struct {
	Cwd     string `json:"cwd"`
	Machine string `json:"machine,omitempty"`
	ID      string `json:"id"`
	Text    string `json:"text"`
}

// ReviewRmParams delete comment ID.
type ReviewRmParams struct {
	Cwd     string `json:"cwd"`
	Machine string `json:"machine,omitempty"`
	ID      string `json:"id"`
}

// ReviewSendParams send every comment as one message to an agent: Terminal
// when the caller names one, else the only agent of Tab in Workspace, else the
// only agent of Workspace.
type ReviewSendParams struct {
	Cwd       string `json:"cwd"`
	Machine   string `json:"machine,omitempty"`
	Workspace string `json:"workspace,omitempty"`
	Tab       string `json:"tab,omitempty"`
	Terminal  string `json:"terminal,omitempty"`
}

// ReviewSendResult says where the comments went and how many.
type ReviewSendResult struct {
	Terminal string `json:"terminal"`
	Sent     int    `json:"sent"`
}

// ReviewWatchParams name the repository holding Cwd, for review.watch and
// review.unwatch.
type ReviewWatchParams struct {
	Cwd string `json:"cwd"`
}
