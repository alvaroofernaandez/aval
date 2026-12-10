package model

import (
	"errors"
	"testing"
)

func TestRenameChangesOnlyTheNameOfAWorkspaceOrATab(t *testing.T) {
	m := replay(t, append(story(),
		Event{Op: OpRename, Workspace: "w1", Name: "core"},
		Event{Op: OpRename, Tab: "t1", Name: "build"}))
	w := m.Workspaces[0]
	if w.Name != "core" || w.Tabs[0].Name != "build" || w.ID != "w1" || w.Tabs[0].ID != "t1" {
		t.Fatalf("workspace %q tab %q (ids %s %s), want core and build with the same ids", w.Name, w.Tabs[0].Name, w.ID, w.Tabs[0].ID)
	}
}

func TestRenameRejectsBadEvents(t *testing.T) {
	m := replay(t, story())
	for _, c := range []struct {
		name string
		e    Event
		want error
	}{
		{"unknown workspace", Event{Op: OpRename, Workspace: "w9", Name: "x"}, ErrNoWorkspace},
		{"unknown tab", Event{Op: OpRename, Tab: "t9", Name: "x"}, ErrNoTab},
		{"a workspace id given as a tab", Event{Op: OpRename, Tab: "w1", Name: "x"}, ErrNoTab},
		{"blank workspace name", Event{Op: OpRename, Workspace: "w1", Name: "  "}, ErrBadName},
		{"blank tab name", Event{Op: OpRename, Tab: "t1"}, ErrBadName},
		{"neither workspace nor tab", Event{Op: OpRename, Name: "x"}, ErrBadID},
		{"both workspace and tab", Event{Op: OpRename, Workspace: "w1", Tab: "t1", Name: "x"}, ErrBadID},
	} {
		if _, err := m.Apply(c.e); !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", c.name, err, c.want)
		}
	}
}

func TestStoreSeqIsTheSeqOfTheLastAppendedEvent(t *testing.T) {
	dir := t.TempDir()
	s, _ := persist(t, dir, story())
	if got := s.Seq(); got != uint64(len(story())) {
		t.Errorf("Seq %d after %d events", got, len(story()))
	}
	if _, m, err := Load(dir); err != nil || m.Workspaces[0].ID != "w1" {
		t.Fatalf("reload: %v", err)
	}
	s2, _, _ := Load(dir)
	if got := s2.Seq(); got != uint64(len(story())) {
		t.Errorf("Seq %d after a reload, want %d", got, len(story()))
	}
}
