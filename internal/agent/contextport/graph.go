package contextport

import (
	"context"
	"errors"
)

// Typed errors of the CodeGraph port. Callers match them with errors.Is.
var (
	// ErrUnavailable: the graph tool is not installed.
	ErrUnavailable = errors.New("contextport: the code graph tool is not available")
	// ErrBackend: the graph tool ran and failed, or printed something unreadable.
	ErrBackend = errors.New("contextport: the code graph tool failed")
)

// Symbol is a function or class in the graph.
type Symbol struct {
	Name string `json:"name"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// Impact is what a change touches.
type Impact struct {
	Summary  string   `json:"summary"`
	Risk     float64  `json:"risk"` // 0 to 1
	Changed  []Symbol `json:"changed"`
	TestGaps []Symbol `json:"test_gaps"`
}

// CodeGraph answers what a change in repo since base touches. The graph itself
// is built and kept fresh by the tool, never by the port.
type CodeGraph interface {
	Name() string
	Available() bool
	// Impact is the empty Impact when nothing changed. A canceled ctx is an
	// error. A missing tool is ErrUnavailable, a failing one ErrBackend.
	Impact(ctx context.Context, repo, base string) (Impact, error)
}

// GraphPassthrough is the adapter for a missing graph tool: it knows of no
// change, so the agent works without the extra context.
type GraphPassthrough struct{}

func (GraphPassthrough) Name() string    { return "passthrough" }
func (GraphPassthrough) Available() bool { return false }

func (GraphPassthrough) Impact(ctx context.Context, repo, base string) (Impact, error) {
	return Impact{}, ctx.Err()
}
