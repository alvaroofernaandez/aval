//go:build unix

package api

import (
	"slices"

	"github.com/alvaroofernaandez/aval/internal/core/model"
)

// DefaultReplayMax is the bytes of output core keeps per terminal for replay
// when Options.ReplayMax is 0. docs/core-protocol.md has the measurement.
const DefaultReplayMax = 256 << 10

// replayChunk is the most bytes in one replayed terminal.output, so its
// base64 line stays far under MaxLine.
const replayChunk = 32 << 10

// stream is what one terminal has printed: its byte count and the last
// bytes, which outlive the process.
type stream struct {
	buf   []byte // at most 2*max bytes; the last max are the replay buffer
	total int64  // bytes printed so far: the seq of the next one
}

// add appends p and returns the seq of its first byte. Hold s.mu.
func (st *stream) add(p []byte, max int) int64 {
	seq := st.total
	st.total += int64(len(p))
	st.buf = append(st.buf, p...)
	if len(st.buf) > 2*max {
		st.buf = st.buf[:copy(st.buf, st.buf[len(st.buf)-max:])]
	}
	return seq
}

// tail is the last n bytes, at most.
func (st *stream) tail(n int) []byte { return st.buf[max(0, len(st.buf)-n):] }

// streamOf is terminal id's stream, made on first use. Hold s.mu.
func (s *Server) streamOf(id model.ID) *stream {
	st := s.streams[id]
	if st == nil {
		st = &stream{}
		s.streams[id] = st
	}
	return st
}

// snapshot copies the replay buffer of terminal id and returns it with the
// seq just after it. A terminal restored from disk has no stream: its saved
// tail counts from 0.
func (s *Server) snapshot(id string) (data []byte, end int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.streams[model.ID(id)]; st != nil {
		return slices.Clone(st.tail(s.replayMax)), st.total
	}
	for _, x := range s.terminals() {
		if string(x.ID) == id {
			tail := x.Tail[max(0, len(x.Tail)-s.replayMax):]
			return slices.Clone(tail), int64(len(x.Tail))
		}
	}
	return nil, 0
}

// replay sends terminal id's replay buffer to c: a terminal.resync first when
// reset is set, then the bytes as terminal.output from their own seq. It
// returns the seq the client is now at, so the writer can skip the queued
// outputs the replay already covers.
func (s *Server) replay(c *conn, id string, reset bool) (int64, error) {
	data, end := s.snapshot(id)
	seq := end - int64(len(data))
	if reset {
		if err := c.send(Event{Event: EvResync, Terminal: id, Seq: seq}); err != nil {
			return 0, err
		}
	}
	for len(data) > 0 {
		n := min(len(data), replayChunk)
		if err := c.send(Event{Event: EvOutput, Terminal: id, Seq: seq, Data: data[:n]}); err != nil {
			return 0, err
		}
		data, seq = data[n:], seq+int64(n)
	}
	return end, nil
}
