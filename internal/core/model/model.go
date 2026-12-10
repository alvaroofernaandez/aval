package model

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// State is where a terminal is in its lifecycle.
type State string

const (
	Created   State = "created"   // declared, process not started yet
	Alive     State = "alive"     // its process runs
	Restoring State = "restoring" // after a restart, waiting for its command to run again
	Exited    State = "exited"    // its process ended; Tail keeps its last output
)

// TailMax bounds the output a terminal keeps, in bytes.
const TailMax = 16 << 10

var (
	ErrUnknownOp     = errors.New("model: unknown event")
	ErrBadID         = errors.New("model: id missing or already in use")
	ErrNoWorkspace   = errors.New("model: no such workspace")
	ErrNoParent      = errors.New("model: no such parent terminal")
	ErrBadTransition = errors.New("model: terminal state change not allowed")
	ErrNoTab         = errors.New("model: no such tab")
	ErrBadName       = errors.New("model: name is blank")
)

// Size is a terminal's size in cells.
type Size struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
}

// Terminal is the process a pane shows.
type Terminal struct {
	ID        ID       `json:"id"`
	Cwd       string   `json:"cwd"`
	Command   []string `json:"command"`
	Size      Size     `json:"size"`
	State     State    `json:"state"`
	NoRestart bool     `json:"no_restart,omitempty"`
	ParentID  ID       `json:"parent_id,omitempty"` // the terminal that started this one
	ExitCode  int      `json:"exit_code,omitempty"`
	Tail      []byte   `json:"tail,omitempty"`
}

// Tab is a layout tree and its panes. A pane is a leaf of the tree and owns
// one terminal: Panes maps each pane id to it.
type Tab struct {
	ID     ID              `json:"id"`
	Name   string          `json:"name"`
	Layout *Node           `json:"layout"`
	Panes  map[ID]Terminal `json:"panes"`
}

// Workspace is a named set of tabs.
type Workspace struct {
	ID   ID     `json:"id"`
	Name string `json:"name"`
	Tabs []Tab  `json:"tabs"`
}

// Model is the whole state of aval core.
type Model struct {
	Workspaces []Workspace `json:"workspaces"`
}

// Op names the change an Event makes.
type Op string

const (
	OpWorkspace Op = "workspace" // new workspace Workspace called Name
	OpTab       Op = "tab"       // new tab Tab called Name in Workspace, with one Pane running Terminal
	OpSplit     Op = "split"     // split Target along Dir with a new Pane running Terminal
	OpClose     Op = "close"     // close Pane; closing the last pane of a tab closes the tab
	OpMove      Op = "move"      // move Pane next to Target, in the same tab, along Dir
	OpResize    Op = "resize"    // grow Pane by Delta thousandths along Dir
	OpRename    Op = "rename"    // rename Workspace or Tab to Name
	OpState     Op = "state"     // Pane's terminal moves to State, with Code and Tail
)

// Event is one change to the model. The ids it creates travel with it, so
// replaying the same events always gives the same ids.
type Event struct {
	Seq       uint64    `json:"seq,omitempty"`
	Op        Op        `json:"op"`
	Workspace ID        `json:"workspace,omitempty"`
	Tab       ID        `json:"tab,omitempty"`
	Pane      ID        `json:"pane,omitempty"`
	Target    ID        `json:"target,omitempty"`
	Name      string    `json:"name,omitempty"`
	Dir       Dir       `json:"dir,omitempty"`
	Delta     int       `json:"delta,omitempty"`
	Terminal  *Terminal `json:"terminal,omitempty"`
	State     State     `json:"state,omitempty"`
	Code      int       `json:"code,omitempty"`
	Tail      []byte    `json:"tail,omitempty"`
}

// Apply returns the model with e applied. It checks e and never changes m.
func (m Model) Apply(e Event) (Model, error) {
	out := m.clone()
	var err error
	switch e.Op {
	case OpWorkspace:
		if !m.fresh(e.Workspace) {
			return m, ErrBadID
		}
		out.Workspaces = append(out.Workspaces, Workspace{ID: e.Workspace, Name: e.Name})
	case OpTab:
		w := slices.IndexFunc(m.Workspaces, func(w Workspace) bool { return w.ID == e.Workspace })
		if w < 0 {
			return m, ErrNoWorkspace
		}
		if e.Terminal == nil || !m.fresh(e.Tab, e.Pane, e.Terminal.ID) {
			return m, ErrBadID
		}
		if !m.hasParent(*e.Terminal) {
			return m, ErrNoParent
		}
		out.Workspaces[w].Tabs = append(out.Workspaces[w].Tabs, Tab{ID: e.Tab, Name: e.Name,
			Layout: &Node{Pane: e.Pane}, Panes: map[ID]Terminal{e.Pane: start(*e.Terminal)}})
	case OpRename:
		err = out.rename(e)
	case OpSplit, OpClose, OpMove, OpResize, OpState:
		err = out.changePane(e)
	default:
		err = ErrUnknownOp
	}
	if err != nil {
		return m, err
	}
	return out, nil
}

// rename sets the name of the workspace or the tab e names, in place.
func (m *Model) rename(e Event) error {
	if (e.Workspace == "") == (e.Tab == "") {
		return ErrBadID
	}
	if strings.TrimSpace(e.Name) == "" {
		return ErrBadName
	}
	if e.Tab == "" {
		w := slices.IndexFunc(m.Workspaces, func(w Workspace) bool { return w.ID == e.Workspace })
		if w < 0 {
			return ErrNoWorkspace
		}
		m.Workspaces[w].Name = e.Name
		return nil
	}
	for i := range m.Workspaces {
		if t := slices.IndexFunc(m.Workspaces[i].Tabs, func(t Tab) bool { return t.ID == e.Tab }); t >= 0 {
			m.Workspaces[i].Tabs[t].Name = e.Name
			return nil
		}
	}
	return ErrNoTab
}

// changePane applies a pane event in place, in the tab holding the pane.
func (m *Model) changePane(e Event) error {
	pane := e.Pane
	if e.Op == OpSplit {
		pane = e.Target
	}
	w, t := m.tabOf(pane)
	if w < 0 {
		return ErrNoPane
	}
	tab := &m.Workspaces[w].Tabs[t]
	var err error
	switch e.Op {
	case OpSplit:
		if e.Terminal == nil || !m.fresh(e.Pane, e.Terminal.ID) {
			return ErrBadID
		}
		if !m.hasParent(*e.Terminal) {
			return ErrNoParent
		}
		tab.Layout, err = Split(tab.Layout, e.Target, e.Pane, e.Dir)
		tab.Panes[e.Pane] = start(*e.Terminal)
	case OpClose:
		tab.Layout, err = Close(tab.Layout, e.Pane)
		delete(tab.Panes, e.Pane)
	case OpMove:
		tab.Layout, err = Move(tab.Layout, e.Pane, e.Target, e.Dir)
	case OpResize:
		tab.Layout, err = Resize(tab.Layout, e.Pane, e.Dir, e.Delta)
	case OpState:
		err = setState(tab.Panes, e)
	}
	if err == nil && tab.Layout == nil {
		m.Workspaces[w].Tabs = slices.Delete(m.Workspaces[w].Tabs, t, t+1)
	}
	return err
}

func setState(panes map[ID]Terminal, e Event) error {
	x := panes[e.Pane]
	if !slices.Contains(transitions[x.State], e.State) {
		return fmt.Errorf("%w: %s to %q", ErrBadTransition, x.State, e.State)
	}
	x.State = e.State
	if e.State == Exited {
		x.ExitCode = e.Code
	}
	if e.Tail != nil {
		x.Tail = slices.Clone(e.Tail[max(0, len(e.Tail)-TailMax):])
	}
	panes[e.Pane] = x
	return nil
}

// transitions lists the states an event may move a terminal to. Alive to Alive
// refreshes the tail; only Restore sets Restoring.
var transitions = map[State][]State{
	Created:   {Alive, Exited},
	Alive:     {Alive, Exited},
	Restoring: {Alive, Exited},
}

func start(x Terminal) Terminal {
	x.State, x.ExitCode, x.Tail = Created, 0, nil
	return x
}

// Check returns ErrBadID for a missing or repeated id and ErrBadLayout for a
// tab whose layout is invalid or does not hold exactly its panes (an orphan).
func (m Model) Check() error {
	var ids []ID
	for _, w := range m.Workspaces {
		ids = append(ids, w.ID)
		for _, t := range w.Tabs {
			ids = append(ids, t.ID)
			panes := Panes(t.Layout)
			if err := Check(t.Layout); err != nil || len(panes) == 0 || len(panes) != len(t.Panes) {
				return fmt.Errorf("%w: tab %s does not hold exactly its panes", ErrBadLayout, t.ID)
			}
			for _, p := range panes {
				x, ok := t.Panes[p]
				if !ok {
					return fmt.Errorf("%w: pane %s has no terminal", ErrBadLayout, p)
				}
				ids = append(ids, p, x.ID)
			}
		}
	}
	if !(Model{}).fresh(ids...) {
		return fmt.Errorf("%w: an id is empty or used twice", ErrBadID)
	}
	return nil
}

// fresh reports whether every id is set and unused in the model.
func (m Model) fresh(ids ...ID) bool {
	used := map[ID]bool{}
	for _, w := range m.Workspaces {
		used[w.ID] = true
		for _, t := range w.Tabs {
			used[t.ID] = true
			for p, x := range t.Panes {
				used[p], used[x.ID] = true, true
			}
		}
	}
	for _, id := range ids {
		if id == "" || used[id] {
			return false
		}
		used[id] = true
	}
	return true
}

// Free reports whether id is set and used by no workspace, tab, pane or terminal.
func (m Model) Free(id ID) bool { return m.fresh(id) }

// hasParent reports whether x names no parent, or one that is a terminal of m.
func (m Model) hasParent(x Terminal) bool {
	if x.ParentID == "" {
		return true
	}
	for _, w := range m.Workspaces {
		for _, t := range w.Tabs {
			for _, p := range t.Panes {
				if p.ID == x.ParentID {
					return true
				}
			}
		}
	}
	return false
}

// tabOf returns the indices of the workspace and tab holding pane, or -1.
func (m Model) tabOf(pane ID) (int, int) {
	for i, w := range m.Workspaces {
		for j, t := range w.Tabs {
			if _, ok := t.Panes[pane]; ok {
				return i, j
			}
		}
	}
	return -1, -1
}

// clone copies the slices and maps Apply writes to; layout nodes and byte
// slices are never changed in place, so they are shared.
func (m Model) clone() Model {
	ws := slices.Clone(m.Workspaces)
	for i := range ws {
		ws[i].Tabs = slices.Clone(ws[i].Tabs)
		for j := range ws[i].Tabs {
			ws[i].Tabs[j].Panes = maps.Clone(ws[i].Tabs[j].Panes)
		}
	}
	return Model{Workspaces: ws}
}
