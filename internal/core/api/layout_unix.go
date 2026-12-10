//go:build unix

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/core/model"
)

// modelSnapshot answers model with the whole model and the seq of its last
// journaled event.
func (s *Server) modelSnapshot(*conn, json.RawMessage) (any, *Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := ModelResult{Seq: s.store.Seq(), Workspaces: []WorkspaceInfo{}}
	for _, w := range s.model.Workspaces {
		wi := WorkspaceInfo{ID: string(w.ID), Name: w.Name, Tabs: []TabInfo{}}
		for _, t := range w.Tabs {
			ti := TabInfo{ID: string(t.ID), Name: t.Name, Layout: t.Layout, Panes: map[string]PaneInfo{}}
			for p, x := range t.Panes {
				ti.Panes[string(p)] = paneInfo(x)
			}
			wi.Tabs = append(wi.Tabs, ti)
		}
		out.Workspaces = append(out.Workspaces, wi)
	}
	return out, nil
}

func paneInfo(x model.Terminal) PaneInfo {
	return PaneInfo{ID: string(x.ID), Cwd: x.Cwd, Command: x.Command, Size: x.Size, State: string(x.State),
		NoRestart: x.NoRestart, ParentID: string(x.ParentID), ExitCode: x.ExitCode}
}

// modelErr is the protocol error of a model error.
func modelErr(err error) *Error {
	switch {
	case errors.Is(err, model.ErrNoPane), errors.Is(err, model.ErrNoWorkspace), errors.Is(err, model.ErrNoTab):
		return errorf(ErrNotFound, "%v", err)
	case errors.Is(err, model.ErrBadID), errors.Is(err, model.ErrNoSplit), errors.Is(err, model.ErrBadLayout),
		errors.Is(err, model.ErrPaneExists), errors.Is(err, model.ErrBadName):
		return errorf(ErrBadRequest, "%v", err)
	}
	return errorf(ErrInternal, "%v", err)
}

// shell is the command of a terminal that names none: $SHELL, else /bin/sh.
func shell() []string {
	if sh := os.Getenv("SHELL"); sh != "" {
		return []string{sh}
	}
	return []string{"/bin/sh"}
}

// paneTerminal is the terminal of pane. Hold s.mu.
func (s *Server) paneTerminal(pane model.ID) (model.Terminal, bool) {
	for _, w := range s.model.Workspaces {
		for _, t := range w.Tabs {
			if x, ok := t.Panes[pane]; ok {
				return x, true
			}
		}
	}
	return model.Terminal{}, false
}

// change applies e under the lock, refusing it when core is closing.
func (s *Server) change(e model.Event) *Error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errorf(ErrInternal, "aval core is closing")
	}
	if err := s.apply(e); err != nil {
		return modelErr(err)
	}
	return nil
}

// paneSplit puts a new terminal in a new pane, second next to p.Pane.
func (s *Server) paneSplit(_ *conn, params json.RawMessage) (any, *Error) {
	var p SplitParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	size, e := runSize(p.Cols, p.Rows)
	if e != nil {
		return nil, e
	}
	if s.o.Spawn == nil {
		return nil, errorf(ErrSpawn, "this core starts no terminals")
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, errorf(ErrInternal, "aval core is closing")
	}
	target, ok := s.paneTerminal(model.ID(p.Pane))
	if !ok {
		s.mu.Unlock()
		return nil, errorf(ErrNotFound, "no pane %s", p.Pane)
	}
	if p.Cwd == "" {
		p.Cwd = target.Cwd
	}
	if len(p.Command) == 0 {
		p.Command = shell()
	}
	id := model.ID(fmt.Sprintf("t%d", s.next))
	s.next++
	x := model.Terminal{ID: id, Cwd: p.Cwd, Command: p.Command, NoRestart: !p.Restart}
	err := s.apply(model.Event{Op: model.OpSplit, Target: model.ID(p.Pane), Pane: id + ".pane", Dir: model.Dir(p.Dir), Terminal: &x})
	if err == nil {
		err = s.apply(model.Event{Op: model.OpState, Pane: id + ".pane", State: model.Alive})
	}
	l := &live{pane: id + ".pane", done: make(chan struct{}), cwd: p.Cwd, at: s.now(), restart: p.Restart}
	if err == nil {
		s.live[id] = l
	}
	s.mu.Unlock()
	if err != nil {
		return nil, modelErr(err)
	}
	if e := s.launch(id, l, p.Command, p.Cwd, size); e != nil {
		return nil, e
	}
	return SplitResult{Pane: string(id + ".pane"), Terminal: string(id)}, nil
}

// paneClose kills the terminal of a pane when it runs, waits for its exit to be
// recorded and closes the pane.
func (s *Server) paneClose(c *conn, params json.RawMessage) (any, *Error) {
	var p PaneCloseParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	s.mu.Lock()
	x, ok := s.paneTerminal(model.ID(p.Pane))
	l := s.live[x.ID]
	starting := l != nil && l.t == nil
	s.mu.Unlock()
	switch {
	case !ok:
		return nil, errorf(ErrNotFound, "no pane %s", p.Pane)
	case starting:
		return nil, errorf(ErrInternal, "terminal %s is still starting: try again", x.ID)
	case l != nil:
		if e := s.stop(string(x.ID), p.Children); e != nil && e != ErrNotRunning {
			return nil, e
		}
		select { // the exit is recorded in the pane: close it after
		case <-l.done:
		case <-c.gone:
			return nil, errorf(ErrInternal, "the client hung up")
		}
	}
	if e := s.change(model.Event{Op: model.OpClose, Pane: model.ID(p.Pane)}); e != nil {
		return nil, e
	}
	return struct{}{}, nil
}

func (s *Server) paneMove(_ *conn, params json.RawMessage) (any, *Error) {
	var p PaneMoveParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	if e := s.change(model.Event{Op: model.OpMove, Pane: model.ID(p.Pane), Target: model.ID(p.Target), Dir: model.Dir(p.Dir)}); e != nil {
		return nil, e
	}
	return struct{}{}, nil
}

func (s *Server) paneResize(_ *conn, params json.RawMessage) (any, *Error) {
	var p PaneResizeParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	if e := s.change(model.Event{Op: model.OpResize, Pane: model.ID(p.Pane), Dir: model.Dir(p.Dir), Delta: p.Delta}); e != nil {
		return nil, e
	}
	return struct{}{}, nil
}

// workspaceNew makes an empty workspace.
func (s *Server) workspaceNew(_ *conn, params json.RawMessage) (any, *Error) {
	var p WorkspaceNewParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	if strings.TrimSpace(p.Name) == "" {
		return nil, errorf(ErrBadRequest, "a workspace needs a name")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errorf(ErrInternal, "aval core is closing")
	}
	id := model.ID(p.ID)
	for n := 1; id == ""; n++ {
		if w := model.ID(fmt.Sprintf("w%d", n)); s.model.Free(w) {
			id = w
		}
	}
	if err := s.apply(model.Event{Op: model.OpWorkspace, Workspace: id, Name: p.Name}); err != nil {
		return nil, modelErr(err)
	}
	return WorkspaceNewResult{ID: string(id)}, nil
}

func (s *Server) workspaceRename(_ *conn, params json.RawMessage) (any, *Error) {
	var p RenameParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	if e := s.change(model.Event{Op: model.OpRename, Workspace: model.ID(p.ID), Name: p.Name}); e != nil {
		return nil, e
	}
	return struct{}{}, nil
}

func (s *Server) tabRename(_ *conn, params json.RawMessage) (any, *Error) {
	var p RenameParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	if e := s.change(model.Event{Op: model.OpRename, Tab: model.ID(p.ID), Name: p.Name}); e != nil {
		return nil, e
	}
	return struct{}{}, nil
}

// tabNew makes a tab with one pane running a new terminal.
func (s *Server) tabNew(_ *conn, params json.RawMessage) (any, *Error) {
	var p TabNewParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	size, e := runSize(p.Cols, p.Rows)
	if e != nil {
		return nil, e
	}
	if s.o.Spawn == nil {
		return nil, errorf(ErrSpawn, "this core starts no terminals")
	}
	if len(p.Command) == 0 {
		p.Command = shell()
	}
	if p.Name == "" {
		p.Name = strings.Join(p.Command, " ")
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, errorf(ErrInternal, "aval core is closing")
	}
	id := model.ID(fmt.Sprintf("t%d", s.next))
	s.next++
	l := &live{pane: id + ".pane", done: make(chan struct{}), cwd: p.Cwd, at: s.now(), restart: p.Restart}
	err := s.newTab(model.ID(p.Workspace), p.Name, model.Terminal{ID: id, Cwd: p.Cwd, Command: p.Command, NoRestart: !p.Restart})
	if err == nil {
		s.live[id] = l
	}
	s.mu.Unlock()
	if err != nil {
		return nil, modelErr(err)
	}
	if e := s.launch(id, l, p.Command, p.Cwd, size); e != nil {
		return nil, e
	}
	return TabNewResult{Tab: string(id + ".tab"), Pane: string(id + ".pane"), Terminal: string(id)}, nil
}
