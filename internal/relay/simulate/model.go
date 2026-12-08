// Package simulate replays recorded agent sessions against relay policies
// and prices each one. It does no I/O: the caller opens the transcripts and
// passes readers. The relay decision is the real relay.Policy.Decide.
package simulate

import "time"

// Cache lifetimes a transcript can show.
const (
	TTL5m = 5 * time.Minute
	TTL1h = time.Hour
)

// Request is one model request of a stream.
type Request struct {
	At      time.Time
	Input   int           // fresh input tokens
	Read    int           // cache read tokens
	Write5m int           // cache write tokens at the 5 minute rate
	Write1h int           // cache write tokens at the 1 hour rate
	Output  int           // output tokens
	TTL     time.Duration // lifetime of the latest cache write seen; 0 when none yet
}

// Context is the prompt size of the request.
func (r Request) Context() int { return r.Input + r.Read + r.Write5m + r.Write1h }

// Stream is the ordered requests of one context chain and its model.
type Stream struct {
	Model string
	Reqs  []Request
}

// Price is what a model charges, in USD per million tokens.
type Price struct{ Input, Output, Write5m, Read float64 }
