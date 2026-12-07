//go:build unix

package api

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/alvaroofernaandez/aval/internal/core/model"
	"github.com/alvaroofernaandez/aval/internal/diffreview"
)

// reviewState is what the review methods keep; the zero value is ready.
type reviewState struct {
	once   sync.Once
	store  *diffreview.Store
	sendMu sync.Mutex // one send at a time: no comment goes out twice
}

// reviewStore keeps the comments in the state dir, apart from the model.
func (s *Server) reviewStore() *diffreview.Store {
	s.review.once.Do(func() { s.review.store = diffreview.NewStore(filepath.Join(s.o.StateDir, "review")) })
	return s.review.store
}

// reviewError maps a diffreview failure to the protocol's error.
func reviewError(err error) *Error {
	switch {
	case errors.Is(err, diffreview.ErrNotRepo), errors.Is(err, diffreview.ErrInvalid):
		return errorf(ErrBadRequest, "%v", err)
	case errors.Is(err, diffreview.ErrNoFile), errors.Is(err, diffreview.ErrNoComment), errors.Is(err, diffreview.ErrNoAgent):
		return errorf(ErrNotFound, "%v", err)
	case errors.Is(err, diffreview.ErrAgentWorking), errors.Is(err, diffreview.ErrAgentBlocked):
		return errorf(ErrAgentBusy, "%v", err)
	}
	return errorf(ErrInternal, "%v", err)
}

// reviewKey is where the comments of the repository holding cwd, on its
// current branch and machine, are kept.
func reviewKey(cwd, machine string) (key, root, branch string, e *Error) {
	root, branch, err := diffreview.Locate(cwd)
	if err != nil {
		return "", "", "", reviewError(err)
	}
	return diffreview.StoreKey(machine, root, branch), root, branch, nil
}

func (s *Server) reviewDiff(_ *conn, params json.RawMessage) (any, *Error) {
	var p ReviewDiffParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	r, err := diffreview.Read(p.Cwd, p.Path)
	if err != nil {
		return nil, reviewError(err)
	}
	if r.Files == nil {
		r.Files = []diffreview.File{}
	}
	return r, nil
}

func (s *Server) reviewLs(_ *conn, params json.RawMessage) (any, *Error) {
	var p ReviewLsParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	key, _, _, e := reviewKey(p.Cwd, p.Machine)
	if e != nil {
		return nil, e
	}
	cs, err := s.reviewStore().List(key)
	if err != nil {
		return nil, reviewError(err)
	}
	return cs, nil
}

func (s *Server) reviewAdd(_ *conn, params json.RawMessage) (any, *Error) {
	var p ReviewAddParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	key, _, _, e := reviewKey(p.Cwd, p.Machine)
	if e != nil {
		return nil, e
	}
	c, err := s.reviewStore().Add(key, diffreview.Comment{Path: p.Path, Side: p.Side, Line: p.Line, Code: p.Code, Text: p.Text})
	if err != nil {
		return nil, reviewError(err)
	}
	return c, nil
}

func (s *Server) reviewEdit(_ *conn, params json.RawMessage) (any, *Error) {
	var p ReviewEditParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	key, _, _, e := reviewKey(p.Cwd, p.Machine)
	if e != nil {
		return nil, e
	}
	c, err := s.reviewStore().Edit(key, p.ID, p.Text)
	if err != nil {
		return nil, reviewError(err)
	}
	return c, nil
}

func (s *Server) reviewRm(_ *conn, params json.RawMessage) (any, *Error) {
	var p ReviewRmParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	key, _, _, e := reviewKey(p.Cwd, p.Machine)
	if e != nil {
		return nil, e
	}
	if err := s.reviewStore().Remove(key, p.ID); err != nil {
		return nil, reviewError(err)
	}
	return struct{}{}, nil
}

// reviewTarget is the running agent the comments go to: the terminal p names,
// else the only agent of the tab, else of the workspace. Several agents and no
// name is ErrAmbiguous; a terminal that reported no agent state is not an agent.
func (s *Server) reviewTarget(p ReviewSendParams) (Terminal, model.ID, *Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var agents []diffreview.Agent
	for _, w := range s.model.Workspaces {
		for _, t := range w.Tabs {
			for _, id := range model.Panes(t.Layout) {
				x := t.Panes[id]
				if l := s.live[x.ID]; l != nil && l.t != nil && l.agent != "" {
					agents = append(agents, diffreview.Agent{Address: string(x.ID), Space: string(w.ID), Tab: string(t.ID), Status: l.agent})
				}
			}
		}
	}
	var target *diffreview.Agent
	if p.Terminal != "" {
		if i := slices.IndexFunc(agents, func(a diffreview.Agent) bool { return a.Address == p.Terminal }); i >= 0 {
			target = &agents[i]
		} else if slices.ContainsFunc(s.terminals(), func(x placed) bool { return string(x.ID) == p.Terminal && s.live[x.ID] == nil }) {
			return nil, "", ErrNotRunning
		} else {
			return nil, "", errorf(ErrNotFound, "%s is not a running agent", p.Terminal)
		}
	} else {
		candidates, _ := diffreview.PickTargets(agents, p.Workspace, p.Tab, "")
		switch len(candidates) {
		case 0:
			return nil, "", reviewError(diffreview.ErrNoAgent)
		case 1:
			target = &candidates[0]
		default:
			ids := make([]string, len(candidates))
			for i, a := range candidates {
				ids[i] = a.Address
			}
			return nil, "", errorf(ErrAmbiguous, "agents %s; name one", strings.Join(ids, " "))
		}
	}
	if err := diffreview.SendBlocker(target); err != nil {
		return nil, "", reviewError(err)
	}
	id := model.ID(target.Address)
	return s.live[id].t, id, nil
}

// reviewSend types every comment of the repository, as one bracketed paste and
// an Enter, into the target agent and deletes them once it is typed.
func (s *Server) reviewSend(_ *conn, params json.RawMessage) (any, *Error) {
	var p ReviewSendParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	if p.Terminal == "" && p.Workspace == "" {
		return nil, errorf(ErrBadRequest, "review.send needs a terminal or a workspace")
	}
	key, root, branch, e := reviewKey(p.Cwd, p.Machine)
	if e != nil {
		return nil, e
	}
	s.review.sendMu.Lock()
	defer s.review.sendMu.Unlock()
	cs, err := s.reviewStore().List(key)
	if err != nil {
		return nil, reviewError(err)
	}
	if len(cs) == 0 {
		return nil, errorf(ErrBadRequest, "no comments to send")
	}
	t, id, e := s.reviewTarget(p)
	if e != nil {
		return nil, e
	}
	msg := diffreview.FormatMessage(diffreview.Message{Repo: filepath.Base(root), Branch: branch, Source: "aval diff review", Comments: cs})
	if _, err := t.Write([]byte("\x1b[200~" + plain(msg) + "\x1b[201~\r")); err != nil {
		return nil, errorf(ErrNotRunning, "%v", err)
	}
	ids := make([]string, len(cs))
	for i, c := range cs {
		ids[i] = c.ID
	}
	if err := s.reviewStore().Remove(key, ids...); err != nil && !errors.Is(err, diffreview.ErrNoComment) {
		return nil, errorf(ErrInternal, "sent to %s, but the comments were not cleared: %v", id, err)
	}
	return ReviewSendResult{Terminal: string(id), Sent: len(cs)}, nil
}

// plain drops the control bytes of s but newline and tab: inside a bracketed
// paste, an Escape in a comment or in the diff's code could end the paste and
// type the rest as keys.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' && r != '\t' || r == 0x7f || r >= 0x80 && r < 0xa0 {
			return -1
		}
		return r
	}, s)
}
