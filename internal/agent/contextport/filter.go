// Package contextport holds the ports behind the tools that shape the agent's
// context: OutputFilter (RTK, command output) and CodeGraph (code-review-graph,
// change impact). Each tool is an adapter; Passthrough is the adapter used when
// the tool is missing, so its absence never blocks a command. Every adapter of
// a port must pass its contract (RunFilterContract, RunGraphContract).
package contextport

import (
	"context"
	"errors"
	"fmt"
)

// ErrRun: the shell that runs a command could not be started.
var ErrRun = errors.New("contextport: the command could not be run")

// Runner starts name with args in dir and returns its stdout and exit code.
// err is set only when the process could not be started or ctx ended it.
type Runner func(ctx context.Context, dir, name string, args ...string) (stdout []byte, exit int, err error)

// OutputFilter shrinks what a command prints before it reaches the agent.
type OutputFilter interface {
	Name() string
	// Available reports whether the tool behind the adapter can be used.
	Available() bool
	Version() string
	// Rewrite is the hook protocol: the command to run instead, and the exit
	// code of `rtk rewrite` (0 rewrite and allow, 1 no equivalent, 2 deny,
	// 3 rewrite and ask, -1 the tool could not be run).
	Rewrite(command string) (string, int)
	// Filter runs command in dir and returns what the agent would see: its
	// stdout and stderr, filtered when the tool has an equivalent and raw
	// otherwise. It never returns more bytes than the raw run, and a missing
	// tool is not an error.
	Filter(ctx context.Context, dir, command string) ([]byte, error)
}

// Passthrough is the adapter for a missing tool: nothing is rewritten and
// Filter is the raw run.
type Passthrough struct{ Run Runner }

func (Passthrough) Name() string                         { return "passthrough" }
func (Passthrough) Available() bool                      { return false }
func (Passthrough) Version() string                      { return "" }
func (Passthrough) Rewrite(command string) (string, int) { return command, 1 }

func (p Passthrough) Filter(ctx context.Context, dir, command string) ([]byte, error) {
	return shell(ctx, p.Run, dir, command)
}

// shell runs command with sh, stderr folded into stdout as the agent sees it.
func shell(ctx context.Context, run Runner, dir, command string) ([]byte, error) {
	out, _, err := run(ctx, dir, "sh", "-c", "exec 2>&1; "+command)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRun, err)
	}
	return out, nil
}
