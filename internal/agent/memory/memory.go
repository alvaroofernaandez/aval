// Package memory is the port behind `aval memory`: save, search and recall
// observations, write session summaries, and move them between stores as
// versioned JSONL. Engram is the first adapter; any store that passes
// RunStoreContract (contract_test.go) can stand behind the port.
package memory

import (
	"context"
	"errors"
	"time"
)

// Typed errors. Callers match them with errors.Is.
var (
	// ErrEmpty: a save without a title or without content.
	ErrEmpty = errors.New("memory: title and content are required")
	// ErrUnavailable: the backing tool is not installed or cannot be started.
	ErrUnavailable = errors.New("memory: the memory tool is not available")
	// ErrBackend: the backing tool ran and failed.
	ErrBackend = errors.New("memory: the memory tool failed")
	// ErrSchema: a JSONL stream that is not a known export of this port.
	ErrSchema = errors.New("memory: unsupported or malformed export")
)

// Defaults an adapter applies to an empty Type or Scope.
const (
	DefaultType  = "manual"
	DefaultScope = "project"
	// TypeSummary is the type of the observation SessionSummary writes.
	TypeSummary = "session_summary"
)

// Observation is one thing worth remembering. ID belongs to the adapter that
// holds it and is never part of an observation's identity.
type Observation struct {
	ID       string `json:"-"`
	Project  string `json:"project,omitempty"`
	Type     string `json:"type"`
	Scope    string `json:"scope"`
	Title    string `json:"title"`
	Content  string `json:"content"`
	TopicKey string `json:"topic_key,omitempty"`
	// CreatedAt is when the store first saved it, zero when the adapter does
	// not know. It is never exported; a topic-key update keeps it.
	CreatedAt time.Time `json:"-"`
}

// Query selects observations. Text is required (ErrEmpty) and every word of
// it must appear in the title or the content, in any case, as a word or the
// start of one (an adapter may match more loosely, never less). Empty Project or Type match everything;
// Limit <= 0 means the adapter's default.
type Query struct {
	Text    string
	Project string
	Type    string
	Limit   int
}

// Store is the port. Every method honours ctx.
type Store interface {
	// Save stores o and returns it with its ID. A non-empty TopicKey updates
	// the observation that has the same project and topic key instead of
	// adding another. A missing title or content is ErrEmpty.
	Save(ctx context.Context, o Observation) (Observation, error)
	// Search returns the matches, most recent first. No match is an empty
	// slice and a nil error.
	Search(ctx context.Context, q Query) ([]Observation, error)
	// Context returns a readable digest of the recent observations of project
	// ("" is every project).
	Context(ctx context.Context, project string) (string, error)
	// SessionSummary saves summary as an observation of type TypeSummary.
	SessionSummary(ctx context.Context, project, summary string) (Observation, error)
	// Export returns every observation of project ("" is every project).
	Export(ctx context.Context, project string) ([]Observation, error)
}

func validate(o Observation) error {
	if o.Title == "" || o.Content == "" {
		return ErrEmpty
	}
	return nil
}

func withDefaults(o Observation) Observation {
	if o.Type == "" {
		o.Type = DefaultType
	}
	if o.Scope == "" {
		o.Scope = DefaultScope
	}
	return o
}
