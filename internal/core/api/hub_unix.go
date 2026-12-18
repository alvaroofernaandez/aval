//go:build unix

package api

import (
	"encoding/json"
	"path/filepath"
	"slices"

	"github.com/alvaroofernaandez/aval/internal/core/doctor"
)

// The hub's read-only methods. Each reads its source outside s.mu.

// hubCwd is the optional absolute cwd of a hub read.
func hubCwd(params json.RawMessage) (string, *Error) {
	var p CwdParams
	if len(params) > 0 {
		if err := decode(params, &p); err != nil {
			return "", err
		}
	}
	if p.Cwd != "" && !filepath.IsAbs(p.Cwd) {
		return "", errorf(ErrBadRequest, "cwd %q is not absolute", p.Cwd)
	}
	return p.Cwd, nil
}

func (s *Server) guardLevels(_ *conn, params json.RawMessage) (any, *Error) {
	cwd, e := hubCwd(params)
	if e != nil {
		return nil, e
	}
	out := GuardLevels{Rules: []GuardRule{}}
	if s.o.Hub.GuardLevels != nil {
		out.Rules = append(out.Rules, s.o.Hub.GuardLevels(cwd)...)
	}
	return out, nil
}

func (s *Server) secretsLs(*conn, json.RawMessage) (any, *Error) {
	out := SecretNames{Names: []string{}}
	if s.o.Hub.SecretNames == nil {
		return out, nil
	}
	names, err := s.o.Hub.SecretNames()
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	out.Names = append(out.Names, names...)
	slices.Sort(out.Names)
	return out, nil
}

func (s *Server) relayStatus(_ *conn, params json.RawMessage) (any, *Error) {
	cwd, e := hubCwd(params)
	if e != nil {
		return nil, e
	}
	if s.o.Hub.RelayStatus == nil {
		return struct{}{}, nil
	}
	st, err := s.o.Hub.RelayStatus(cwd)
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	return st, nil
}

func (s *Server) doctorRun(*conn, json.RawMessage) (any, *Error) {
	out := []doctor.Result{}
	if s.o.Hub.Doctor == nil {
		return out, nil
	}
	rs, err := s.o.Hub.Doctor()
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	return append(out, rs...), nil
}
