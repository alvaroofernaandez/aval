//go:build unix

package api

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/core/model"
)

// bg is the workspace of the terminals started by run, one tab each.
const bg model.ID = "bg"

// live is a terminal whose process this server started and that has not
// exited yet.
type live struct {
	pane model.ID
	t    Terminal // nil until Spawn returns
	tail []byte   // the last model.TailMax bytes of output
	done chan struct{}
}

// apply applies e to the model, then appends it to the journal; the model
// changes only when both succeed. Hold s.mu.
func (s *Server) apply(e model.Event) error {
	m, err := s.model.Apply(e)
	if err != nil {
		return err
	}
	if err := s.store.Append(e); err != nil {
		return err
	}
	s.model = m
	return nil
}

// nextID is the number after the highest terminal id tN in m.
func nextID(m model.Model) int {
	n := 0
	for _, w := range m.Workspaces {
		for _, t := range w.Tabs {
			for _, x := range t.Panes {
				if k, err := strconv.Atoi(strings.TrimPrefix(string(x.ID), "t")); err == nil {
					n = max(n, k)
				}
			}
		}
	}
	return n + 1
}

// run starts a command in a new tab of the bg workspace. Its terminal is
// marked NoRestart: after a core restart it comes back exited.
func (s *Server) run(_ *conn, params json.RawMessage) (any, *Error) {
	var p RunParams
	if err := json.Unmarshal(params, &p); err != nil || len(p.Command) == 0 {
		return nil, errorf(ErrBadRequest, "run needs a command")
	}
	if s.o.Spawn == nil {
		return nil, errorf(ErrSpawn, "this core starts no terminals")
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, errorf(ErrInternal, "aval core is closing")
	}
	id := model.ID(fmt.Sprintf("t%d", s.next))
	s.next++
	l := &live{pane: id + ".pane", done: make(chan struct{})}
	err := s.addTab(id, p)
	if err == nil {
		s.live[id] = l
	}
	s.mu.Unlock()
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	t, err := s.o.Spawn(p.Command, p.Cwd, sink{s, id})
	if err != nil {
		s.exited(id, 127)
		return nil, errorf(ErrSpawn, "%s: %v", p.Command[0], err)
	}
	s.mu.Lock()
	l.t = t
	closed := s.closed // Close saw no terminal to kill
	s.mu.Unlock()
	if closed {
		_ = t.Kill()
	}
	return RunResult{ID: string(id)}, nil
}

// addTab records terminal id as alive in a new tab of bg. Hold s.mu.
func (s *Server) addTab(id model.ID, p RunParams) error {
	if !slices.ContainsFunc(s.model.Workspaces, func(w model.Workspace) bool { return w.ID == bg }) {
		if err := s.apply(model.Event{Op: model.OpWorkspace, Workspace: bg, Name: "background"}); err != nil {
			return err
		}
	}
	x := model.Terminal{ID: id, Cwd: p.Cwd, Command: p.Command, NoRestart: true}
	tab := model.Event{Op: model.OpTab, Workspace: bg, Tab: id + ".tab", Pane: id + ".pane",
		Name: strings.Join(p.Command, " "), Terminal: &x}
	if err := s.apply(tab); err != nil {
		return err
	}
	return s.apply(model.Event{Op: model.OpState, Pane: id + ".pane", State: model.Alive})
}

// exited records the end of terminal id with its output tail.
func (s *Server) exited(id model.ID, code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.live[id]
	if l == nil {
		return
	}
	delete(s.live, id)
	err := s.apply(model.Event{Op: model.OpState, Pane: l.pane, State: model.Exited, Code: code, Tail: l.tail})
	if err != nil && s.failed == nil {
		s.failed = fmt.Errorf("api: recording the exit of %s: %w", id, err)
	}
	close(l.done)
}

// sink is what terminal id reports to.
type sink struct {
	s  *Server
	id model.ID
}

func (k sink) Output(p []byte) {
	k.s.mu.Lock()
	defer k.s.mu.Unlock()
	if l := k.s.live[k.id]; l != nil {
		l.tail = append(l.tail, p...)
		l.tail = l.tail[max(0, len(l.tail)-model.TailMax):]
	}
}

func (k sink) AgentState(string) {} // reaches clients through the event stream

func (k sink) Exit(code int) { k.s.exited(k.id, code) }
