//go:build unix

package api

import (
	"encoding/json"
	"time"
)

func (s *Server) now() time.Time {
	if s.o.Now != nil {
		return s.o.Now()
	}
	return time.Now()
}

// spend is the session spend of the agent that runs in cwd since at, nil when
// it is not known. It may read files: never call it holding s.mu.
func (s *Server) spend(cwd string, at time.Time) *float64 {
	if s.o.Spend == nil {
		return nil
	}
	if usd, ok := s.o.Spend(cwd, at); ok {
		return &usd
	}
	return nil
}

// agents lists the agents by urgency, the one that needs the person first,
// each with its spend.
func (s *Server) agents(*conn, json.RawMessage) (any, *Error) {
	s.mu.Lock()
	type where struct {
		cwd string
		at  time.Time
	}
	started := map[string]where{}
	for id, l := range s.live {
		started[string(id)] = where{l.cwd, l.at}
	}
	ordered := s.tracker.Order()
	s.mu.Unlock()
	out := make([]AgentInfo, 0, len(ordered))
	for _, a := range ordered {
		w := started[a.ID]
		out = append(out, AgentInfo{Terminal: a.ID, State: a.State, Since: a.Since, SpendUSD: s.spend(w.cwd, w.at), Kind: a.Kind, Msg: a.Msg, Tool: a.Tool})
	}
	return out, nil
}

// focus records whether the calling client's window has the focus.
func (s *Server) focus(c *conn, params json.RawMessage) (any, *Error) {
	var p FocusParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.focused != p.Focused {
		c.focused = p.Focused
		if p.Focused {
			s.focused.Add(1)
		} else {
			s.focused.Add(-1)
		}
	}
	return struct{}{}, nil
}
