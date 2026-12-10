//go:build unix

package api

import (
	"encoding/json"
	"slices"

	"github.com/alvaroofernaandez/aval/internal/core/agentstate"
)

// subscriber is a connection that asked for events.
type subscriber struct {
	q    *queue
	only map[string]bool // the terminals it wants; nil is every one
}

func (s *Server) subscribe(c *conn, params json.RawMessage) (any, *Error) {
	var p SubscribeParams
	if len(params) > 0 {
		if e := decode(params, &p); e != nil {
			return nil, e
		}
	}
	if c.sub != nil {
		return nil, errorf(ErrBadRequest, "already subscribed")
	}
	sub := &subscriber{q: newQueue()}
	sub.q.lossless = p.Replay
	if len(p.Terminals) > 0 {
		sub.only = map[string]bool{}
		for _, t := range p.Terminals {
			sub.only[t] = true
		}
	}
	base := s.runSnapshot() // before the answer, so a run that changes right after it is seen
	s.mu.Lock()
	s.subs[c] = sub
	s.syncRuns(base)
	if p.Replay { // queued under the lock, so no output slips between the replay and the live stream
		for _, x := range s.terminals() {
			if sub.only == nil || sub.only[string(x.ID)] {
				sub.q.push(Event{Event: evReplay, Terminal: string(x.ID)})
			}
		}
	}
	s.mu.Unlock()
	c.sub = sub // handle starts the writer once this answer is sent
	return struct{}{}, nil
}

// publish queues e for every subscriber that wants it. It never waits on a
// socket; a subscriber whose queue refuses e is closed. Hold s.mu: one
// publish at a time keeps the order of each terminal's events.
func (s *Server) publish(e Event) {
	for c, sub := range s.subs {
		if e.Terminal != "" && sub.only != nil && !sub.only[e.Terminal] {
			continue
		}
		if !sub.q.push(e) {
			delete(s.subs, c)
			c.c.Close()
		}
	}
}

// write sends c's queued events until the connection ends. A replay or resync
// marker becomes the terminal's replay buffer, and the queued outputs that
// buffer already covers are skipped by their seq.
func (s *Server) write(c *conn, done <-chan struct{}) {
	covered := map[string]int64{} // per terminal: the seq the client is at after a replay
	for {
		select {
		case <-c.sub.q.ready:
		case <-done:
			return
		}
		for _, e := range c.sub.q.pop() {
			var err error
			switch {
			case e.Event == evReplay || e.Event == EvResync:
				covered[e.Terminal], err = s.replay(c, e.Terminal, e.Event == EvResync)
			case e.Event == EvOutput && e.Seq+int64(len(e.Data)) <= covered[e.Terminal]:
			default:
				err = c.send(e)
			}
			if err != nil {
				return
			}
		}
	}
}

// output and agentState publish what terminal id reported, while it lives.
// seq is the offset of p in the terminal's output. Hold s.mu.
func (s *Server) output(id string, seq int64, p []byte) {
	s.publish(Event{Event: EvOutput, Terminal: id, Seq: seq, Data: slices.Clone(p)})
}

func (s *Server) agentState(id, state string, p Prompt, spend *float64) {
	tr := s.tracker.Record(id, state, s.now())
	s.tracker.Ask(id, agentstate.Prompt{Kind: p.Kind, Msg: p.Msg})
	if s.o.Notify != nil {
		s.o.Notify.Transition(id, tr) // before the event: a client that saw it can wait for the notice
	}
	s.publish(Event{Event: EvAgentState, Terminal: id, State: state, From: tr.From, At: tr.At, SpendUSD: spend, Kind: p.Kind, Msg: p.Msg, Tool: agentstate.ToolOf(p.Msg)})
}
