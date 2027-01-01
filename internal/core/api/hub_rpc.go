package api

import (
	"cmp"
	"encoding/json"
	"path/filepath"
	"slices"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/doctor"
	"github.com/alvaroofernaandez/aval/internal/core/secrets"
	"github.com/alvaroofernaandez/aval/internal/release"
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
	var out GuardLevels
	if s.o.Hub.GuardLevels != nil {
		out = s.o.Hub.GuardLevels(cwd)
	}
	if out.Rules == nil {
		out.Rules = []GuardRule{}
	}
	return out, nil
}

func (s *Server) guardWhy(_ *conn, params json.RawMessage) (any, *Error) {
	if s.o.Hub.GuardWhy == nil {
		return nil, errorf(ErrInternal, "this core cannot explain the guard")
	}
	var p GuardWhyParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	if p.Command == "" {
		return nil, errorf(ErrBadRequest, "guard.why needs a command")
	}
	if p.Cwd != "" && !filepath.IsAbs(p.Cwd) {
		return nil, errorf(ErrBadRequest, "cwd %q is not absolute", p.Cwd)
	}
	return s.o.Hub.GuardWhy(p.Cwd, p.Command), nil
}

func (s *Server) secretsLs(_ *conn, params json.RawMessage) (any, *Error) {
	cwd, e := hubCwd(params)
	if e != nil {
		return nil, e
	}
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
	if cwd != "" && s.o.Hub.DokployTarget != nil {
		if t, err := s.o.Hub.DokployTarget(cwd); err == nil {
			out.Dokploy = &t
		}
	}
	if cwd == "" || s.o.Hub.SecretManifest == nil {
		return out, nil
	}
	// An unreadable manifest leaves the entries out, never the names.
	es, err := s.o.Hub.SecretManifest(cwd)
	if err != nil {
		return out, nil
	}
	used, refs := s.secretUses(), s.secretRefs(cwd)
	for _, st := range secrets.States(es, out.Names) {
		e := SecretEntry{Name: st.Name, Var: st.Var, Env: st.Env, State: st.State, Reason: st.Reason}
		if t, ok := used[st.Name]; ok {
			e.LastUsed = &t
		}
		e.Refs = refs[cmp.Or(st.Var, st.Name)]
		if len(e.Refs) > maxSecretRefs {
			e.Refs, e.RefsMore = e.Refs[:maxSecretRefs], len(e.Refs)-maxSecretRefs
		}
		out.Entries = append(out.Entries, e)
	}
	return out, nil
}

// maxSecretRefs caps the code references of one secrets.ls entry.
const maxSecretRefs = 20

// secretUses is each secret's newest use; an unreadable log is no uses.
func (s *Server) secretUses() map[string]time.Time {
	out := map[string]time.Time{}
	if s.o.Hub.SecretUses == nil {
		return out
	}
	us, _ := s.o.Hub.SecretUses()
	for _, u := range us {
		for _, n := range u.Names {
			if u.Time.After(out[n]) {
				out[n] = u.Time.UTC()
			}
		}
	}
	return out
}

// secretRefs is each variable's lines in the repository holding cwd; an
// unreadable tree is no refs.
func (s *Server) secretRefs(cwd string) map[string][]SecretRef {
	out := map[string][]SecretRef{}
	if s.o.Hub.SecretRefs == nil {
		return out
	}
	ns, _ := s.o.Hub.SecretRefs(cwd)
	for _, n := range ns {
		r := SecretRef{Path: n.Path, Line: n.Line}
		if !slices.Contains(out[n.Name], r) { // a line reading the variable twice is one ref
			out[n.Name] = append(out[n.Name], r)
		}
	}
	return out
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

func (s *Server) relayNoteSet(_ *conn, params json.RawMessage) (any, *Error) {
	var p RelayNoteParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	if p.On == nil {
		return nil, errorf(ErrBadRequest, "relay.note.set needs on")
	}
	if s.o.Hub.RelayNoteSet == nil {
		return nil, errorf(ErrInternal, "no relay note source")
	}
	note, err := s.o.Hub.RelayNoteSet(*p.On)
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	return RelayNote{Note: note}, nil
}

func (s *Server) relayLog(_ *conn, params json.RawMessage) (any, *Error) {
	cwd, e := hubCwd(params)
	if e != nil {
		return nil, e
	}
	if s.o.Hub.RelayLog == nil {
		return []struct{}{}, nil
	}
	rows, err := s.o.Hub.RelayLog(cwd)
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	return rows, nil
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

func (s *Server) notesLs(_ *conn, params json.RawMessage) (any, *Error) {
	cwd, e := hubCwd(params)
	if e != nil {
		return nil, e
	}
	if cwd == "" {
		return nil, errorf(ErrBadRequest, "notes.ls needs a cwd")
	}
	out := []Note{}
	if s.o.Hub.Notes == nil {
		return out, nil
	}
	ns, ok := s.o.Hub.Notes(cwd)
	if !ok {
		return nil, errorf(ErrBadRequest, "cwd %q is in no repository", cwd)
	}
	return append(out, ns...), nil
}

func (s *Server) lessonsLs(*conn, json.RawMessage) (any, *Error) {
	out := []Lesson{}
	if s.o.Hub.Lessons != nil {
		out = append(out, s.o.Hub.Lessons()...)
	}
	return out, nil
}

func (s *Server) backupsLs(*conn, json.RawMessage) (any, *Error) {
	out := []Backup{}
	if s.o.Hub.Backups == nil {
		return out, nil
	}
	bs, err := s.o.Hub.Backups()
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	return append(out, bs...), nil
}

func (s *Server) devLs(*conn, json.RawMessage) (any, *Error) {
	out := []Sandbox{}
	if s.o.Hub.Sandboxes == nil {
		return out, nil
	}
	sb, err := s.o.Hub.Sandboxes()
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	return append(out, sb...), nil
}

func (s *Server) updateCheck(*conn, json.RawMessage) (any, *Error) {
	current := cmp.Or(s.o.Build, "dev")
	out := UpdateCheck{Current: current, Channel: release.Channel(current)}
	if s.o.Hub.Update != nil {
		out.Latest, out.Checked = s.o.Hub.Update(current)
		out.Checked = out.Checked.UTC()
	}
	return out, nil
}

func (s *Server) hooksLs(_ *conn, params json.RawMessage) (any, *Error) {
	cwd, e := hubCwd(params)
	if e != nil {
		return nil, e
	}
	out := []Hook{}
	if s.o.Hub.Hooks != nil {
		out = append(out, s.o.Hub.Hooks(cwd)...)
	}
	return out, nil
}

func (s *Server) historySearch(_ *conn, params json.RawMessage) (any, *Error) {
	var p HistoryParams
	if len(params) > 0 {
		if e := decode(params, &p); e != nil {
			return nil, e
		}
	}
	if p.Cwd != "" && !filepath.IsAbs(p.Cwd) {
		return nil, errorf(ErrBadRequest, "cwd %q is not absolute", p.Cwd)
	}
	if p.Limit < 0 || p.Limit > HistoryLimitMax {
		return nil, errorf(ErrBadRequest, "history.search needs a limit of 1 to %d", HistoryLimitMax)
	}
	p.Limit = cmp.Or(p.Limit, HistoryLimit)
	var out History
	if s.o.Hub.History != nil {
		out = s.o.Hub.History(p)
	}
	if out.Rows == nil {
		out.Rows = []HistoryRow{}
	}
	return out, nil
}
