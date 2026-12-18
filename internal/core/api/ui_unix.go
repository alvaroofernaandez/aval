//go:build unix

package api

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/model"
)

// panel is a UIPanel and what the person answered to its current revision.
// changed is closed, and replaced, whenever the panel is shown or answered.
type panel struct {
	UIPanel
	seq     int             // creation order
	answer  json.RawMessage // nil until answered
	changed chan struct{}
}

func (s *Server) uiShow(_ *conn, params json.RawMessage) (any, *Error) {
	var p ShowParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	if p.Kind == "" || !json.Valid(p.Payload) {
		return nil, errorf(ErrBadRequest, "ui.show needs a kind and a JSON payload")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	pn := s.panels[p.ID]
	switch {
	case p.ID == "":
		s.nextPanel++
		id := fmt.Sprintf("u%d", s.nextPanel)
		pn = &panel{UIPanel: UIPanel{ID: id}, seq: s.nextPanel}
		s.panels[id] = pn
	case pn == nil:
		return nil, errorf(ErrNotFound, "no panel %q", p.ID)
	}
	pn.Kind, pn.Payload, pn.answer, pn.Terminal = p.Kind, p.Payload, nil, ""
	if _, ok := s.live[model.ID(p.Terminal)]; ok && p.Terminal != "" {
		pn.Terminal = p.Terminal
	}
	pn.Rev++
	if pn.changed != nil {
		close(pn.changed)
	}
	pn.changed = make(chan struct{})
	shown := pn.UIPanel
	s.publish(Event{Event: EvUIShown, UI: &shown})
	return ShowResult{ID: pn.ID, Rev: pn.Rev}, nil
}

// uiLs lists the panels in creation order, for a client that connected after
// ui.shown was sent.
func (s *Server) uiLs(*conn, json.RawMessage) (any, *Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ps := make([]*panel, 0, len(s.panels))
	for _, pn := range s.panels {
		ps = append(ps, pn)
	}
	slices.SortFunc(ps, func(a, b *panel) int { return a.seq - b.seq })
	out := make([]UIListItem, len(ps))
	for i, pn := range ps {
		out[i] = UIListItem{ID: pn.ID, Kind: pn.Kind, Rev: pn.Rev, Payload: pn.Payload, Answered: pn.answer != nil, Terminal: pn.Terminal}
	}
	return out, nil
}

func (s *Server) uiAnswer(_ *conn, params json.RawMessage) (any, *Error) {
	var p AnswerParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	if !json.Valid(p.Answer) {
		return nil, errorf(ErrBadRequest, "ui.answer needs a JSON answer")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	pn := s.panels[p.ID]
	switch {
	case pn == nil:
		return nil, errorf(ErrNotFound, "no panel %q", p.ID)
	case pn.Rev != p.Rev:
		return nil, errorf(ErrStale, "panel %s is at revision %d, the answer is to %d", p.ID, pn.Rev, p.Rev)
	case pn.answer != nil:
		return nil, errorf(ErrBadRequest, "panel %s revision %d is already answered", p.ID, p.Rev)
	}
	pn.answer = p.Answer
	close(pn.changed)
	pn.changed = make(chan struct{})
	return struct{}{}, nil
}

func (s *Server) uiWait(c *conn, params json.RawMessage) (any, *Error) {
	var p UIWaitParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	var timeout <-chan time.Time
	if p.TimeoutMS > 0 {
		tm := time.NewTimer(time.Duration(p.TimeoutMS) * time.Millisecond)
		defer tm.Stop()
		timeout = tm.C
	}
	for {
		s.mu.Lock()
		pn := s.panels[p.ID]
		switch {
		case pn == nil:
			s.mu.Unlock()
			return nil, errorf(ErrNotFound, "no panel %q", p.ID)
		case pn.Rev != p.Rev:
			s.mu.Unlock()
			return nil, errorf(ErrStale, "panel %s is at revision %d, the wait is on %d", p.ID, pn.Rev, p.Rev)
		case pn.answer != nil:
			s.mu.Unlock()
			return UIWaitResult{Answer: pn.answer}, nil
		}
		changed := pn.changed
		s.mu.Unlock()
		select {
		case <-changed:
		case <-timeout:
			return nil, ErrTimeout
		case <-c.gone:
			return nil, errorf(ErrInternal, "the client hung up")
		}
	}
}
