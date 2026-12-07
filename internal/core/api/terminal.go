package api

// Spawner starts cmd in cwd and returns its terminal. The terminal reports to
// sink from its own goroutines, never from inside Spawner. aval core's PTY
// (#11) plugs in here; tests use a fake.
type Spawner func(cmd []string, cwd string, sink Sink) (Terminal, error)

// Terminal is a running process the server can type into and stop.
type Terminal interface {
	Write(p []byte) (int, error)
	// Kill stops the process; its Exit still reaches the sink.
	Kill() error
}

// Sink receives what one terminal reports, one call at a time and in order:
// output and agent states, then Exit once, last.
type Sink interface {
	Output(p []byte)
	AgentState(state string)
	Exit(code int)
}

// ErrSpawn is a command that did not start.
var ErrSpawn = &Error{Code: "spawn", Message: "the command did not start"}

// RunParams start Command in Cwd, in the background.
type RunParams struct {
	Command []string `json:"command"`
	Cwd     string   `json:"cwd"`
}

// RunResult names the new terminal.
type RunResult struct {
	ID string `json:"id"`
}
