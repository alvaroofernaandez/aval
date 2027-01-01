package api

// Size is a terminal's size in cells. The zero Size means none was asked for:
// the terminal keeps the default of its PTY.
type Size struct{ Rows, Cols uint16 }

// Spawner starts cmd in cwd at size and returns its terminal. The terminal
// reports to sink from its own goroutines, never from inside Spawner. aval
// core's PTY (#11) plugs in here; tests use a fake.
type Spawner func(cmd []string, cwd string, size Size, env []string, sink Sink) (Terminal, error)

// Terminal is a running process the server can type into and stop.
type Terminal interface {
	Write(p []byte) (int, error)
	// Kill stops the process; its Exit still reaches the sink.
	Kill() error
	// Resize tells the program its terminal is now rows by cols.
	Resize(rows, cols uint16) error
}

// Prompt is what a blocked agent asks, as it reported it: Kind is permission,
// question or auth; both are empty for any other state.
type Prompt struct {
	Kind string
	Msg  string
}

// Sink receives what one terminal reports, one call at a time and in order:
// output and agent states, then Exit once, last.
type Sink interface {
	Output(p []byte)
	AgentState(state string, p Prompt)
	Exit(code int)
}

// The errors of the terminal methods.
var (
	ErrNotRunning = &Error{Code: "not_running", Message: "the terminal has exited"}
	ErrTimeout    = &Error{Code: "timeout", Message: "the terminal is still running"}
	ErrSpawn      = &Error{Code: "spawn", Message: "the command did not start"}
)

// ErrHasChildren is a kill of a terminal that has live sub-agents, without
// KillParams.Children, or a task.rm of a worktree where terminals run; its
// message lists their ids.
var ErrHasChildren = &Error{Code: "has_children", Message: "the terminal has live children"}

// RunParams start Command in Cwd, in the background. Parent is the terminal
// starting it, a live one; Workspace is where its tab goes (created when it
// does not exist), "bg" when empty. Cols and Rows, both or neither, are the
// size of the terminal in cells from its first output. Restart runs Command
// again, with the same id, after a core restart; without it the terminal comes
// back exited.
type RunParams struct {
	Command   []string `json:"command"`
	Cwd       string   `json:"cwd"`
	Parent    string   `json:"parent,omitempty"`
	Workspace string   `json:"workspace,omitempty"`
	Restart   bool     `json:"restart,omitempty"`
	Cols      int      `json:"cols,omitempty"`
	Rows      int      `json:"rows,omitempty"`
}

// ResizeParams set the size of terminal ID in cells, each 1 to 65535.
type ResizeParams struct {
	ID   string `json:"id"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

// RunResult names the new terminal.
type RunResult struct {
	ID string `json:"id"`
}

// SendParams type Data into terminal ID.
type SendParams struct {
	ID   string `json:"id"`
	Data []byte `json:"data"`
}

// WaitParams wait for terminal ID to exit, at most TimeoutMS milliseconds
// (0: no limit).
type WaitParams struct {
	ID        string `json:"id"`
	TimeoutMS int64  `json:"timeout_ms,omitempty"`
}

// WaitResult is the exited terminal and the last bytes it printed.
type WaitResult struct {
	TerminalInfo
	Tail []byte `json:"tail"`
}

// KillParams stop terminal ID. A terminal with live sub-agents is refused
// with ErrHasChildren unless Children is set, which stops them first.
type KillParams struct {
	ID       string `json:"id"`
	Children bool   `json:"children,omitempty"`
}
