package model

import (
	"errors"
	"testing"
)

func TestParentIDPersistsAndMustNameATerminal(t *testing.T) {
	child := term("x3")
	child.ParentID = "x1"
	events := append(story(), Event{Op: OpTab, Workspace: "w1", Tab: "t2", Name: "sub", Pane: "p3", Terminal: child})
	dir := t.TempDir()
	_, m := persist(t, dir, events)
	if got := m.Workspaces[0].Tabs[1].Panes["p3"].ParentID; got != "x1" {
		t.Fatalf("ParentID = %q, want x1", got)
	}
	if got := load(t, dir).Workspaces[0].Tabs[1].Panes["p3"].ParentID; got != "x1" {
		t.Fatalf("after a restart ParentID = %q, want x1", got)
	}

	orphan := term("x4")
	orphan.ParentID = "nope"
	for _, e := range []Event{
		{Op: OpTab, Workspace: "w1", Tab: "t3", Name: "o", Pane: "p4", Terminal: orphan},
		{Op: OpSplit, Target: "p1", Pane: "p4", Dir: Row, Terminal: orphan},
	} {
		if _, err := m.Apply(e); !errors.Is(err, ErrNoParent) {
			t.Errorf("%s with an unknown parent: error = %v, want ErrNoParent", e.Op, err)
		}
	}
}
