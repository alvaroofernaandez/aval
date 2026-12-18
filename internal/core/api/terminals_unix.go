//go:build unix

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/model"
)

// bg is the workspace of the terminals started by run, one tab each.
const bg model.ID = "bg"

// live is a terminal whose process this server started and that has not
// exited yet.
type live struct {
	pane  model.ID
	t     Terminal // nil until Spawn returns
	agent string   // the last agent state reported, empty until one is
	cwd   string
	at    time.Time // when the terminal started
	done  chan struct{}

	restart bool // run again after a core restart
	closing bool // core is closing: its exit is not the terminal's own
	killed  bool // a client killed it: final even when restart is set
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
	e.Seq = s.store.Seq()
	s.publish(Event{Event: EvModel, Change: &e})
	return nil
}

// placed is a terminal and the workspace holding it.
type placed struct {
	model.Terminal
	ws model.ID
}

// terminals lists the model's terminals, workspace by workspace, tab by tab,
// in layout order. Hold s.mu.
func (s *Server) terminals() []placed {
	var out []placed
	for _, w := range s.model.Workspaces {
		for _, t := range w.Tabs {
			for _, p := range model.Panes(t.Layout) {
				out = append(out, placed{t.Panes[p], w.ID})
			}
		}
	}
	return out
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

func decode(params json.RawMessage, v any) *Error {
	if err := json.Unmarshal(params, v); err != nil {
		return errorf(ErrBadRequest, "%v", err)
	}
	return nil
}

func (s *Server) ls(*conn, json.RawMessage) (any, *Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []TerminalInfo{}
	for _, x := range s.terminals() {
		out = append(out, info(x))
	}
	return out, nil
}

func info(x placed) TerminalInfo {
	return TerminalInfo{ID: string(x.ID), Command: x.Command, Cwd: x.Cwd, State: string(x.State), ExitCode: x.ExitCode,
		Parent: string(x.ParentID), Workspace: string(x.ws)}
}

// run starts a command in a new tab of the workspace p names, bg by default.
// Unless p.Restart is set its terminal is marked NoRestart: after a core
// restart it comes back exited.
func (s *Server) run(_ *conn, params json.RawMessage) (any, *Error) {
	var p RunParams
	if e := decode(params, &p); e != nil || len(p.Command) == 0 {
		return nil, errorf(ErrBadRequest, "run needs a command")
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
	if p.Workspace == "" {
		p.Workspace = string(bg)
	}
	if e := s.liveParent(p.Parent); e != nil {
		s.mu.Unlock()
		return nil, e
	}
	id := model.ID(fmt.Sprintf("t%d", s.next))
	s.next++
	l := &live{pane: id + ".pane", done: make(chan struct{}), cwd: p.Cwd, at: s.now(), restart: p.Restart}
	err := s.addTab(id, p)
	if err == nil {
		s.live[id] = l
	}
	s.mu.Unlock()
	if errors.Is(err, model.ErrBadID) {
		return nil, errorf(ErrBadRequest, "workspace %q: %v", p.Workspace, err)
	}
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	if e := s.launch(id, l, p.Command, p.Cwd, size); e != nil {
		return nil, e
	}
	return RunResult{ID: string(id)}, nil
}

// terminalEnv is what every terminal adds to the core's environment: its own
// id, so a program inside (genui) can name the terminal it runs in.
func terminalEnv(id model.ID) []string { return []string{"AVAL_TERMINAL=" + string(id)} }

// launch starts command for terminal id, already in the model and in s.live as
// l. A command that does not start leaves the terminal exited with 127.
func (s *Server) launch(id model.ID, l *live, command []string, cwd string, size Size) *Error {
	t, err := s.o.Spawn(command, cwd, size, terminalEnv(id), sink{s, id})
	if err != nil {
		s.exited(id, 127)
		return errorf(ErrSpawn, "%s: %v", command[0], err)
	}
	s.mu.Lock()
	l.t = t
	closed := s.closed // Close saw no terminal to kill
	s.mu.Unlock()
	if closed {
		_ = t.Kill()
	}
	return nil
}

// runSize is the size asked for: none when both cols and rows are 0.
func runSize(cols, rows int) (Size, *Error) {
	if cols == 0 && rows == 0 {
		return Size{}, nil
	}
	return cells(rows, cols)
}

// cells is rows by cols as a Size, each 1 to 65535.
func cells(rows, cols int) (Size, *Error) {
	if rows < 1 || rows > math.MaxUint16 || cols < 1 || cols > math.MaxUint16 {
		return Size{}, errorf(ErrBadRequest, "cols and rows must be 1 to %d, got %d and %d", math.MaxUint16, cols, rows)
	}
	return Size{Rows: uint16(rows), Cols: uint16(cols)}, nil
}

// resize sets the size of a running terminal.
func (s *Server) resize(_ *conn, params json.RawMessage) (any, *Error) {
	var p ResizeParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	size, e := cells(p.Rows, p.Cols)
	if e != nil {
		return nil, e
	}
	t, e := s.running(p.ID)
	if e != nil {
		return nil, e
	}
	if err := t.Resize(size.Rows, size.Cols); err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	return struct{}{}, nil
}

// liveParent is nil when parent is empty or a terminal still running. Hold s.mu.
func (s *Server) liveParent(parent string) *Error {
	if parent == "" || s.live[model.ID(parent)] != nil {
		return nil
	}
	if slices.ContainsFunc(s.terminals(), func(x placed) bool { return string(x.ID) == parent }) {
		return ErrNotRunning
	}
	return errorf(ErrNotFound, "no parent terminal %s", parent)
}

// addTab records terminal id as alive in a new tab of workspace p.Workspace,
// created when it is missing. Hold s.mu.
func (s *Server) addTab(id model.ID, p RunParams) error {
	ws := model.ID(p.Workspace)
	if !slices.ContainsFunc(s.model.Workspaces, func(w model.Workspace) bool { return w.ID == ws }) {
		name := p.Workspace
		if ws == bg {
			name = "background"
		}
		if err := s.apply(model.Event{Op: model.OpWorkspace, Workspace: ws, Name: name}); err != nil {
			return err
		}
	}
	x := model.Terminal{ID: id, Cwd: p.Cwd, Command: p.Command, NoRestart: !p.Restart, ParentID: model.ID(p.Parent)}
	return s.newTab(ws, strings.Join(p.Command, " "), x)
}

// newTab records terminal x as alive in a new tab of workspace ws. Hold s.mu.
func (s *Server) newTab(ws model.ID, name string, x model.Terminal) error {
	tab := model.Event{Op: model.OpTab, Workspace: ws, Tab: x.ID + ".tab", Pane: x.ID + ".pane", Name: name, Terminal: &x}
	if err := s.apply(tab); err != nil {
		return err
	}
	return s.apply(model.Event{Op: model.OpState, Pane: x.ID + ".pane", State: model.Alive})
}

// running returns the process of terminal id: ErrNotRunning when it has
// exited, ErrNotFound when there is no such terminal.
func (s *Server) running(id string) (Terminal, *Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l := s.live[model.ID(id)]; l != nil && l.t != nil {
		return l.t, nil
	}
	if slices.ContainsFunc(s.terminals(), func(x placed) bool { return string(x.ID) == id }) {
		return nil, ErrNotRunning
	}
	return nil, ErrNotFound
}

func (s *Server) send(_ *conn, params json.RawMessage) (any, *Error) {
	var p SendParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	t, e := s.running(p.ID)
	if e != nil {
		return nil, e
	}
	if _, err := t.Write(p.Data); err != nil {
		return nil, errorf(ErrNotRunning, "%v", err)
	}
	return struct{}{}, nil
}

// kill stops a terminal; one that has already exited is left as it is.
func (s *Server) kill(_ *conn, params json.RawMessage) (any, *Error) {
	var p KillParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	if e := s.stop(p.ID, p.Children); e != nil && e != ErrNotRunning {
		return nil, e
	}
	return struct{}{}, nil
}

// stop kills the running terminal id, and first its live children when
// children is set: ErrHasChildren when there are some and it is not. A refused
// stop leaves every terminal restartable; a stopped one is final.
func (s *Server) stop(id string, children bool) *Error {
	t, e := s.running(id)
	if e != nil {
		return e
	}
	kids := s.liveChildren(model.ID(id))
	if len(kids) > 0 && !children {
		return errorf(ErrHasChildren, "%s has live children: %s", id, strings.Join(kids, " "))
	}
	s.markKilled(append(kids, id))
	for _, k := range slices.Backward(kids) { // deepest first
		if kt, e := s.running(k); e == nil {
			if err := kt.Kill(); err != nil {
				return errorf(ErrInternal, "%v", err)
			}
		}
	}
	if err := t.Kill(); err != nil {
		return errorf(ErrInternal, "%v", err)
	}
	return nil
}

// markKilled makes the exit of the terminals ids final: they are not restarted.
func (s *Server) markKilled(ids []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		if l := s.live[model.ID(id)]; l != nil {
			l.killed = true
		}
	}
}

// liveChildren is the ids of the running descendants of id, nearest first.
func (s *Server) liveChildren(id model.ID) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	queue := []model.ID{id}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, x := range s.terminals() {
			if x.ParentID == parent {
				queue = append(queue, x.ID)
				if s.live[x.ID] != nil {
					out = append(out, string(x.ID))
				}
			}
		}
	}
	return out
}

// wait answers when the terminal has exited, or ErrTimeout after TimeoutMS.
// A terminal with no process (restored, never started) is answered as it is.
func (s *Server) wait(c *conn, params json.RawMessage) (any, *Error) {
	var p WaitParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	s.mu.Lock()
	l := s.live[model.ID(p.ID)]
	s.mu.Unlock()
	if l != nil {
		var timeout <-chan time.Time
		if p.TimeoutMS > 0 {
			tm := time.NewTimer(time.Duration(p.TimeoutMS) * time.Millisecond)
			defer tm.Stop()
			timeout = tm.C
		}
		select {
		case <-l.done:
		case <-timeout:
			return nil, ErrTimeout
		case <-c.gone: // nobody to answer: stop waiting
			return nil, errorf(ErrInternal, "the client hung up")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.terminals() {
		if string(x.ID) == p.ID {
			return WaitResult{TerminalInfo: info(x), Tail: x.Tail}, nil
		}
	}
	return nil, ErrNotFound
}

// exited records the end of terminal id with its output tail. A restartable
// terminal that core stopped by closing is recorded alive instead, which
// Restore turns into restoring.
func (s *Server) exited(id model.ID, code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.live[id]
	if l == nil {
		return
	}
	delete(s.live, id)
	s.tracker.Forget(string(id))
	e := model.Event{Op: model.OpState, Pane: l.pane, State: model.Exited, Code: code, Tail: slices.Clone(s.streamOf(id).tail(model.TailMax))}
	if l.restart && l.closing && !l.killed {
		e.State, e.Code = model.Alive, 0 // saved alive: the next core runs it again
	}
	err := s.apply(e)
	if err != nil && s.failed == nil {
		s.failed = fmt.Errorf("api: recording the exit of %s: %w", id, err)
	}
	if e.State == model.Exited { // not a core that closes and will run it again
		s.publish(Event{Event: EvExit, Terminal: string(id), ExitCode: &code})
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
		seq := k.s.streamOf(k.id).add(p, max(k.s.replayMax, model.TailMax))
		k.s.output(string(k.id), seq, p)
	}
}

func (k sink) AgentState(state string, p Prompt) {
	k.s.mu.Lock()
	l := k.s.live[k.id]
	k.s.mu.Unlock()
	if l == nil {
		return
	}
	spend := k.s.spend(l.cwd, l.at) // reads transcripts: never under the lock
	k.s.mu.Lock()
	defer k.s.mu.Unlock()
	if l = k.s.live[k.id]; l != nil {
		l.agent = state
		k.s.agentState(string(k.id), state, p, spend)
	}
}

func (k sink) Exit(code int) { k.s.exited(k.id, code) }
