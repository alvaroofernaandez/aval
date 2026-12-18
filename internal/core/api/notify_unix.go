//go:build unix

package api

import (
	"encoding/json"

	"github.com/alvaroofernaandez/aval/internal/core/agentstate"
)

func (s *Server) notifyGet(*conn, json.RawMessage) (any, *Error) {
	c := agentstate.DefaultConfig()
	if s.o.Notify != nil {
		c = s.o.Notify.Current()
	}
	return s.notifySettings(c), nil
}

// notifySet replaces the whole config: validated as the file is, saved, then
// used from the next transition on. Nothing changes when either step fails.
func (s *Server) notifySet(_ *conn, params json.RawMessage) (any, *Error) {
	var p NotifySettings
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	var start, end string
	if p.DND != nil {
		start, end = p.DND.Start, p.DND.End
	}
	c, err := agentstate.NewConfig(p.Sound.Enabled, p.Sound.Blocked, p.Sound.Done, start, end)
	if err != nil {
		return nil, errorf(ErrBadRequest, "%v", err)
	}
	s.notifyMu.Lock() // two sets leave the file and the live config in the same order
	defer s.notifyMu.Unlock()
	if s.o.NotifySave != nil {
		if err := s.o.NotifySave(c); err != nil {
			return nil, errorf(ErrInternal, "%v", err)
		}
	}
	if s.o.Notify != nil {
		s.o.Notify.SetConfig(c)
	}
	return s.notifySettings(c), nil
}

func (s *Server) notifySettings(c agentstate.Config) NotifySettings {
	out := NotifySettings{Sound: NotifySound{Enabled: c.Sound, Blocked: c.BlockedSound, Done: c.DoneSound}, Path: s.o.NotifyPath}
	if start, end, ok := c.DND(); ok {
		out.DND = &NotifyDND{Start: start, End: end}
	}
	return out
}
