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
