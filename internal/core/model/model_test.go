package model

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func term(id ID) *Terminal {
	return &Terminal{ID: id, Cwd: "/work", Command: []string{"sh"}, Size: Size{Cols: 80, Rows: 24}}
}

// story builds a workspace with one tab split in two: p1 runs x1, p2 runs x2,
// which cannot restart and has exited.
func story() []Event {
	x2 := term("x2")
	x2.NoRestart = true
	return []Event{
		{Op: OpWorkspace, Workspace: "w1", Name: "aval"},
		{Op: OpTab, Workspace: "w1", Tab: "t1", Name: "dev", Pane: "p1", Terminal: term("x1")},
		{Op: OpSplit, Target: "p1", Pane: "p2", Dir: Row, Terminal: x2},
		{Op: OpState, Pane: "p1", State: Alive},
		{Op: OpState, Pane: "p2", State: Alive},
		{Op: OpState, Pane: "p2", State: Exited, Code: 1, Tail: []byte("bye")},
	}
}

func replay(t testing.TB, events []Event) Model {
	t.Helper()
	var m Model
	for _, e := range events {
		var err error
		if m, err = m.Apply(e); err != nil {
			t.Fatalf("apply %s: %v", e.Op, err)
		}
		if err := m.Check(); err != nil {
			t.Fatalf("after %s: %v", e.Op, err)
		}
	}
	return m
}

func TestApplyBuildsTheTreeTheEventsDescribe(t *testing.T) {
	m := replay(t, story())
	x1, x2 := *term("x1"), *term("x2")
	x1.State = Alive
	x2.NoRestart, x2.State, x2.ExitCode, x2.Tail = true, Exited, 1, []byte("bye")
	want := Model{Workspaces: []Workspace{{ID: "w1", Name: "aval", Tabs: []Tab{{
		ID: "t1", Name: "dev", Layout: two(), Panes: map[ID]Terminal{"p1": x1, "p2": x2},
	}}}}}
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("model\n%s\nwant\n%s", dumpModel(m), dumpModel(want))
	}
}

func TestApplyLeavesItsInputUntouched(t *testing.T) {
	m := replay(t, story())
	before := dumpModel(m)
	for _, e := range []Event{
		{Op: OpSplit, Target: "p1", Pane: "p3", Dir: Column, Terminal: term("x3")},
		{Op: OpClose, Pane: "p1"},
		{Op: OpResize, Pane: "p1", Dir: Row, Delta: 100},
		{Op: OpState, Pane: "p1", State: Exited, Tail: []byte("x")},
	} {
		if _, err := m.Apply(e); err != nil {
			t.Fatalf("apply %s: %v", e.Op, err)
		}
		if got := dumpModel(m); got != before {
			t.Fatalf("apply %s changed its input:\n%s", e.Op, got)
		}
	}
}

func TestClosingTheLastPaneClosesItsTab(t *testing.T) {
	m := replay(t, append(story(), Event{Op: OpClose, Pane: "p1"}, Event{Op: OpClose, Pane: "p2"}))
	if tabs := m.Workspaces[0].Tabs; len(tabs) != 0 {
		t.Fatalf("tabs %+v, want none", tabs)
	}
}

func TestApplyRejectsBadEvents(t *testing.T) {
	m := replay(t, story())
	for _, c := range []struct {
		name string
		e    Event
		want error
	}{
		{"unknown op", Event{Op: "teleport"}, ErrUnknownOp},
		{"workspace id taken", Event{Op: OpWorkspace, Workspace: "w1"}, ErrBadID},
		{"workspace without id", Event{Op: OpWorkspace}, ErrBadID},
		{"tab in no workspace", Event{Op: OpTab, Workspace: "w9", Tab: "t2", Pane: "p3", Terminal: term("x3")}, ErrNoWorkspace},
		{"tab id taken", Event{Op: OpTab, Workspace: "w1", Tab: "t1", Pane: "p3", Terminal: term("x3")}, ErrBadID},
		{"tab without terminal", Event{Op: OpTab, Workspace: "w1", Tab: "t2", Pane: "p3"}, ErrBadID},
		{"terminal id taken", Event{Op: OpSplit, Target: "p1", Pane: "p3", Dir: Row, Terminal: term("x1")}, ErrBadID},
		{"pane id taken", Event{Op: OpSplit, Target: "p1", Pane: "p2", Dir: Row, Terminal: term("x3")}, ErrBadID},
		{"split an unknown pane", Event{Op: OpSplit, Target: "p9", Pane: "p3", Dir: Row, Terminal: term("x3")}, ErrNoPane},
		{"close an unknown pane", Event{Op: OpClose, Pane: "p9"}, ErrNoPane},
		{"move to another tab's pane", Event{Op: OpMove, Pane: "p1", Target: "p9", Dir: Row}, ErrNoPane},
		{"resize across no split", Event{Op: OpResize, Pane: "p1", Dir: Column, Delta: 10}, ErrNoSplit},
		{"exited back to alive", Event{Op: OpState, Pane: "p2", State: Alive}, ErrBadTransition},
		{"unknown state", Event{Op: OpState, Pane: "p1", State: "sleeping"}, ErrBadTransition},
	} {
		if _, err := m.Apply(c.e); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.name, err, c.want)
		}
	}
}

func TestStateKeepsABoundedTail(t *testing.T) {
	out := bytes.Repeat([]byte("a"), TailMax)
	out = append(out, "the end"...)
	m := replay(t, append(story(), Event{Op: OpState, Pane: "p1", State: Exited, Tail: out}))
	tail := m.Workspaces[0].Tabs[0].Panes["p1"].Tail
	if len(tail) != TailMax || !bytes.HasSuffix(tail, []byte("the end")) {
		t.Fatalf("tail of %d bytes ending %q, want the last %d bytes", len(tail), tail[len(tail)-7:], TailMax)
	}
}

func TestCheckFindsAnOrphanPaneAndARepeatedID(t *testing.T) {
	m := replay(t, story())
	m.Workspaces[0].Tabs[0].Layout = leafOf("p1")
	if err := m.Check(); !errors.Is(err, ErrBadLayout) {
		t.Errorf("error %v, want ErrBadLayout for p2 outside the layout", err)
	}
	m = replay(t, story())
	if m.Workspaces[0].ID = "t1"; !errors.Is(m.Check(), ErrBadID) {
		t.Errorf("error %v, want ErrBadID for t1 used twice", m.Check())
	}
}

func dumpModel(m Model) string { b, _ := json.MarshalIndent(m, "", " "); return string(b) }
