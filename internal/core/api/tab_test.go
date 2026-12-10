//go:build unix

package api_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

func newWorkspace(t *testing.T, c *client.Conn, p api.WorkspaceNewParams) string {
	t.Helper()
	var r api.WorkspaceNewResult
	if err := c.Call("workspace.new", p, &r); err != nil {
		t.Fatalf("workspace.new %+v: %v", p, err)
	}
	return r.ID
}

func TestWorkspaceNewTakesTheIDOrTheFirstFreeNumber(t *testing.T) {
	var sp spawned
	c := dial(t, start(t, api.Options{Spawn: sp.spawn}))
	if id := newWorkspace(t, c, api.WorkspaceNewParams{ID: "api", Name: "API"}); id != "api" {
		t.Errorf("id %q, want api", id)
	}
	for _, want := range []string{"w1", "w2"} {
		if id := newWorkspace(t, c, api.WorkspaceNewParams{Name: "x"}); id != want {
			t.Errorf("id %q, want %s", id, want)
		}
	}
	newWorkspace(t, c, api.WorkspaceNewParams{ID: "w4", Name: "x"})
	newWorkspace(t, c, api.WorkspaceNewParams{ID: "w3", Name: "x"})
	if id := newWorkspace(t, c, api.WorkspaceNewParams{Name: "x"}); id != "w5" {
		t.Errorf("id %q, want w5, the first free after w4", id)
	}
	got := snapshot(t, c).Workspaces
	if got[0].ID != "api" || got[0].Name != "API" || len(got[0].Tabs) != 0 || len(got) != 6 {
		t.Errorf("workspaces %+v, want api first, empty, and six in all", got)
	}
}

func TestTabNewMakesAOnePaneTabInAWorkspace(t *testing.T) {
	var sp spawned
	t.Setenv("SHELL", "/bin/zsh")
	c := dial(t, start(t, api.Options{Spawn: sp.spawn}))
	newWorkspace(t, c, api.WorkspaceNewParams{ID: "w1", Name: "dev"})
	var r api.TabNewResult
	if err := c.Call("tab.new", api.TabNewParams{Workspace: "w1", Cwd: "/src", Cols: 100, Rows: 30}, &r); err != nil {
		t.Fatal(err)
	}
	if r != (api.TabNewResult{Tab: "t1.tab", Pane: "t1.pane", Terminal: "t1"}) {
		t.Fatalf("result %+v, want t1.tab, t1.pane and t1", r)
	}
	if err := c.Call("tab.new", api.TabNewParams{Workspace: "w1", Name: "edit", Cwd: "/src", Command: []string{"vim"}, Restart: true}, &r); err != nil {
		t.Fatal(err)
	}
	tabs := snapshot(t, c).Workspaces[0].Tabs
	if len(tabs) != 2 || tabs[0].Name != "/bin/zsh" || tabs[1].Name != "edit" {
		t.Fatalf("tabs %+v, want /bin/zsh and edit", tabs)
	}
	if p := tabs[0].Panes["t1.pane"]; p.State != "alive" || p.Cwd != "/src" || !p.NoRestart || tabs[1].Panes["t2.pane"].NoRestart {
		t.Errorf("t1 %+v, t2 %+v: want alive in /src, t1 without restart and t2 with it", p, tabs[1].Panes["t2.pane"])
	}
	if want := [][]string{{"/bin/zsh"}, {"vim"}}; !reflect.DeepEqual(sp.calls, want) || sp.term(0).sized() != (api.Size{Rows: 30, Cols: 100}) {
		t.Errorf("spawned %v at %+v, want the shell at 30 by 100 and vim", sp.calls, sp.term(0).sized())
	}
}

func TestRenameChangesAWorkspaceAndATab(t *testing.T) {
	var sp spawned
	c := dial(t, start(t, api.Options{Spawn: sp.spawn}))
	run(t, c, "make")
	for _, k := range []struct{ method, id string }{{"workspace.rename", "bg"}, {"tab.rename", "t1.tab"}} {
		if err := c.Call(k.method, api.RenameParams{ID: k.id, Name: "new name"}, nil); err != nil {
			t.Fatalf("%s: %v", k.method, err)
		}
	}
	w := snapshot(t, c).Workspaces[0]
	if w.Name != "new name" || w.Tabs[0].Name != "new name" {
		t.Errorf("names %q and %q, want both renamed", w.Name, w.Tabs[0].Name)
	}
}

func TestTabAndWorkspaceMethodsAnswerTheirErrorCodes(t *testing.T) {
	var sp spawned
	c := dial(t, start(t, api.Options{Spawn: sp.spawn}))
	run(t, c, "make")
	for _, k := range []struct {
		name, method string
		params       any
		want         *api.Error
	}{
		{"workspace id of a workspace", "workspace.new", api.WorkspaceNewParams{ID: "bg", Name: "x"}, api.ErrBadRequest},
		{"workspace id of a tab", "workspace.new", api.WorkspaceNewParams{ID: "t1.tab", Name: "x"}, api.ErrBadRequest},
		{"workspace id of a pane", "workspace.new", api.WorkspaceNewParams{ID: "t1.pane", Name: "x"}, api.ErrBadRequest},
		{"workspace id of a terminal", "workspace.new", api.WorkspaceNewParams{ID: "t1", Name: "x"}, api.ErrBadRequest},
		{"workspace with a blank name", "workspace.new", api.WorkspaceNewParams{ID: "w1", Name: " "}, api.ErrBadRequest},
		{"rename unknown workspace", "workspace.rename", api.RenameParams{ID: "w9", Name: "x"}, api.ErrNotFound},
		{"rename unknown tab", "tab.rename", api.RenameParams{ID: "t9.tab", Name: "x"}, api.ErrNotFound},
		{"rename a workspace as a tab", "tab.rename", api.RenameParams{ID: "bg", Name: "x"}, api.ErrNotFound},
		{"rename to a blank name", "workspace.rename", api.RenameParams{ID: "bg", Name: ""}, api.ErrBadRequest},
		{"rename a tab to a blank name", "tab.rename", api.RenameParams{ID: "t1.tab", Name: "\t"}, api.ErrBadRequest},
		{"tab in an unknown workspace", "tab.new", api.TabNewParams{Workspace: "w9", Cwd: "/w"}, api.ErrNotFound},
		{"tab with a command that does not start", "tab.new", api.TabNewParams{Workspace: "bg", Cwd: "/w", Command: []string{"missing"}}, api.ErrSpawn},
		{"tab with one of cols and rows", "tab.new", api.TabNewParams{Workspace: "bg", Cwd: "/w", Cols: 80}, api.ErrBadRequest},
	} {
		if err := c.Call(k.method, k.params, nil); !errors.Is(err, k.want) {
			t.Errorf("%s: %v, want %s", k.name, err, k.want.Code)
		}
	}
	if got := snapshot(t, c).Workspaces; len(got) != 1 {
		t.Errorf("workspaces %+v, want only bg: no refused call may create one", got)
	}
}

func TestWorkspacesTabsAndNamesSurviveACoreRestart(t *testing.T) {
	var sp spawned
	t.Chdir(t.TempDir())
	stop := serve(t, api.Options{Spawn: sp.spawn})
	c := dial(t, "core.sock")
	newWorkspace(t, c, api.WorkspaceNewParams{ID: "w1", Name: "dev"})
	if err := c.Call("tab.new", api.TabNewParams{Workspace: "w1", Cwd: "/src", Command: []string{"vim"}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call("tab.rename", api.RenameParams{ID: "t1.tab", Name: "editor"}, nil); err != nil {
		t.Fatal(err)
	}
	stop()

	serve(t, api.Options{Spawn: sp.spawn})
	w := snapshot(t, dial(t, "core.sock")).Workspaces
	if len(w) != 1 || w[0].Name != "dev" || len(w[0].Tabs) != 1 || w[0].Tabs[0].Name != "editor" {
		t.Errorf("after restart %+v, want dev with the tab editor", w)
	}
}

func TestEveryLayoutMethodPublishesItsChangeWithTheNextSeq(t *testing.T) {
	var sp spawned
	sock := start(t, api.Options{Spawn: sp.spawn})
	c := dial(t, sock)
	run(t, c, "make")
	split(t, c, api.SplitParams{Pane: "t1.pane", Dir: "row"})
	sub := dial(t, sock)
	if err := sub.Subscribe(); err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct {
		method string
		params any
	}{
		{"workspace.new", api.WorkspaceNewParams{ID: "w1", Name: "x"}},
		{"workspace.rename", api.RenameParams{ID: "w1", Name: "y"}},
		{"tab.rename", api.RenameParams{ID: "t1.tab", Name: "y"}},
		{"pane.resize", api.PaneResizeParams{Pane: "t1.pane", Dir: "row", Delta: 10}},
		{"pane.move", api.PaneMoveParams{Pane: "t2.pane", Target: "t1.pane", Dir: "column"}},
		{"tab.new", api.TabNewParams{Workspace: "w1", Cwd: "/w"}},
		{"pane.split", api.SplitParams{Pane: "t2.pane", Dir: "row"}},
		{"pane.close", api.PaneCloseParams{Pane: "t2.pane"}},
	} {
		before := snapshot(t, c).Seq
		if err := c.Call(k.method, k.params, nil); err != nil {
			t.Fatalf("%s: %v", k.method, err)
		}
		e, err := sub.Next()
		if err != nil || e.Event != api.EvModel || e.Change.Seq != before+1 {
			t.Errorf("%s: event %+v, %v, want model.changed with change.seq %d", k.method, e, err, before+1)
		}
		for after := snapshot(t, c).Seq; before+1 < after; before++ { // the other events of the call
			if _, err := sub.Next(); err != nil {
				t.Fatal(err)
			}
		}
	}
}
