//go:build unix

package api

import "encoding/json"

// usage lists each provider in use with its 7-day spend and limit share. It
// reads transcripts: it never holds s.mu.
func (s *Server) usage(*conn, json.RawMessage) (any, *Error) {
	out := []ProviderUsage{}
	if s.o.Usage == nil {
		return out, nil
	}
	rows, err := s.o.Usage()
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	return append(out, rows...), nil
}

// usageWindow lists each provider in use with its open 5-hour block. Like
// usage it reads transcripts and never holds s.mu.
func (s *Server) usageWindow(*conn, json.RawMessage) (any, *Error) {
	out := []WindowUsage{}
	if s.o.UsageWindow == nil {
		return out, nil
	}
	rows, err := s.o.UsageWindow()
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	return append(out, rows...), nil
}

// usageWeek is the 7-day view of usage. Like usage it reads transcripts and
// never holds s.mu. Lists are never null.
func (s *Server) usageWeek(*conn, json.RawMessage) (any, *Error) {
	var w WeekUsage
	if s.o.UsageWeek != nil {
		var err error
		if w, err = s.o.UsageWeek(); err != nil {
			return nil, errorf(ErrInternal, "%v", err)
		}
	}
	w.Days = append([]DayUsage{}, w.Days...)
	w.Agents = append([]AgentUsage{}, w.Agents...)
	w.Limits = append([]WeekLimit{}, w.Limits...)
	return w, nil
}
