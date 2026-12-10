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
