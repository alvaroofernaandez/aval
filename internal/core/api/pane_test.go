//go:build unix

package api_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
	"github.com/alvaroofernaandez/aval/internal/core/model"
)

func split(t *testing.T, c *client.Conn, p api.SplitParams) api.SplitResult {
	t.Helper()
	var r api.SplitResult
	if err := c.Call("pane.split", p, &r); err != nil {
		t.Fatalf("pane.split %+v: %v", p, err)
	}
	return r
}

// layoutOf is the layout of the only tab of the only workspace.
func layoutOf(t *testing.T, c *client.Conn) *model.Node {
	t.Helper()
	m := snapshot(t, c)
	if len(m.Workspaces) != 1 || len(m.Workspaces[0].Tabs) != 1 {
		t.Fatalf("model %+v, want one workspace with one tab", m)
	}
	return m.Workspaces[0].Tabs[0].Layout
}

// ended reports whether the terminal has exited.
func (f *fakeTerm) ended() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.done
}

func two(dir model.Dir, ratio int, a, b model.ID) *model.Node {
	return &model.Node{Dir: dir, Ratio: ratio, A: &model.Node{Pane: a}, B: &model.Node{Pane: b}}
}

func TestSplitAddsASecondPaneWithItsOwnTerminal(t *testing.T) {
	var sp spawned
	t.Setenv("SHELL", "")
	c := dial(t, start(t, api.Options{Spawn: sp.spawn}))
	run(t, c, "make")
	r := split(t, c, api.SplitParams{Pane: "t1.pane", Dir: "row", Cols: 90, Rows: 30})
	if r != (api.SplitResult{Pane: "t2.pane", Terminal: "t2"}) {
		t.Fatalf("result %+v, want t2.pane and t2", r)
	}
	if got := layoutOf(t, c); !reflect.DeepEqual(got, two(model.Row, 500, "t1.pane", "t2.pane")) {
		t.Errorf("layout %+v, want t1 and t2 side by side at 500", got)
	}
	pane := snapshot(t, c).Workspaces[0].Tabs[0].Panes["t2.pane"]
	want := api.PaneInfo{ID: "t2", Cwd: "/w", Command: []string{"/bin/sh"}, State: "alive", NoRestart: true}
	if !reflect.DeepEqual(pane, want) {
		t.Errorf("t2 pane %+v, want %+v (cwd of t1, default shell, no restart)", pane, want)
	}
	if got := sp.term(1).sized(); got != (api.Size{Rows: 30, Cols: 90}) {
		t.Errorf("t2 started at %+v, want 30 by 90", got)
	}
}

func TestSplitTakesItsCommandCwdAndRestart(t *testing.T) {
	var sp spawned
	t.Setenv("SHELL", "/bin/zsh")
	c := dial(t, start(t, api.Options{Spawn: sp.spawn}))
	run(t, c, "make")
	split(t, c, api.SplitParams{Pane: "t1.pane", Dir: "column"})
	split(t, c, api.SplitParams{Pane: "t1.pane", Dir: "column", Cwd: "/other", Command: []string{"vim", "a"}, Restart: true})
	if want := [][]string{{"make"}, {"/bin/zsh"}, {"vim", "a"}}; !reflect.DeepEqual(sp.calls, want) || sp.cwds[2] != "/other" {
		t.Errorf("spawned %v in %v, want make, $SHELL and vim a in /other", sp.calls, sp.cwds)
	}
	panes := snapshot(t, c).Workspaces[0].Tabs[0].Panes
	if panes["t2.pane"].NoRestart != true || panes["t3.pane"].NoRestart != false {
		t.Errorf("no_restart of t2 and t3: %v %v, want true and false", panes["t2.pane"].NoRestart, panes["t3.pane"].NoRestart)
	}
}

func TestPaneMethodsAnswerTheirErrorCodes(t *testing.T) {
	var sp spawned
	c := dial(t, start(t, api.Options{Spawn: sp.spawn}))
	run(t, c, "make")
	run(t, c, "make")
	split(t, c, api.SplitParams{Pane: "t1.pane", Dir: "row"})
	for _, k := range []struct {
		name, method string
		params       any
		want         *api.Error
	}{
		{"split unknown pane", "pane.split", api.SplitParams{Pane: "t9.pane", Dir: "row"}, api.ErrNotFound},
		{"split bad dir", "pane.split", api.SplitParams{Pane: "t1.pane", Dir: "diagonal"}, api.ErrBadRequest},
		{"split command that does not start", "pane.split", api.SplitParams{Pane: "t1.pane", Dir: "row", Command: []string{"missing"}}, api.ErrSpawn},
		{"close unknown pane", "pane.close", api.PaneCloseParams{Pane: "t9.pane"}, api.ErrNotFound},
		{"move unknown pane", "pane.move", api.PaneMoveParams{Pane: "t9.pane", Target: "t1.pane", Dir: "row"}, api.ErrNotFound},
		{"move to a pane of another tab", "pane.move", api.PaneMoveParams{Pane: "t3.pane", Target: "t2.pane", Dir: "row"}, api.ErrNotFound},
		{"move bad dir", "pane.move", api.PaneMoveParams{Pane: "t3.pane", Target: "t1.pane", Dir: ""}, api.ErrBadRequest},
		{"resize unknown pane", "pane.resize", api.PaneResizeParams{Pane: "t9.pane", Dir: "row", Delta: 10}, api.ErrNotFound},
		{"resize bad dir", "pane.resize", api.PaneResizeParams{Pane: "t1.pane", Dir: "up", Delta: 10}, api.ErrBadRequest},
		{"resize across no split", "pane.resize", api.PaneResizeParams{Pane: "t1.pane", Dir: "column", Delta: 10}, api.ErrBadRequest},
		{"resize in a tab with no split", "pane.resize", api.PaneResizeParams{Pane: "t2.pane", Dir: "row", Delta: 10}, api.ErrBadRequest},
	} {
		if err := c.Call(k.method, k.params, nil); !errors.Is(err, k.want) {
			t.Errorf("%s: %v, want %s", k.name, err, k.want.Code)
		}
	}
}

func TestResizeMovesTheBorderAndKeepsEachSideAboveTheMinimum(t *testing.T) {
	var sp spawned
	c := dial(t, start(t, api.Options{Spawn: sp.spawn}))
	run(t, c, "make")
	split(t, c, api.SplitParams{Pane: "t1.pane", Dir: "row"})
	for _, k := range []struct{ delta, ratio int }{{100, 600}, {-200, 400}, {5000, model.RatioTotal - model.RatioMin}} {
		if err := c.Call("pane.resize", api.PaneResizeParams{Pane: "t1.pane", Dir: "row", Delta: k.delta}, nil); err != nil {
			t.Fatal(err)
		}
		if got := layoutOf(t, c); got.Ratio != k.ratio {
			t.Errorf("after delta %d ratio %d, want %d", k.delta, got.Ratio, k.ratio)
		}
	}
}

func TestMovePutsAPaneNextToAnother(t *testing.T) {
	var sp spawned
	c := dial(t, start(t, api.Options{Spawn: sp.spawn}))
	run(t, c, "make")
	split(t, c, api.SplitParams{Pane: "t1.pane", Dir: "row"})
	split(t, c, api.SplitParams{Pane: "t2.pane", Dir: "row"})
	if err := c.Call("pane.move", api.PaneMoveParams{Pane: "t3.pane", Target: "t1.pane", Dir: "column"}, nil); err != nil {
		t.Fatal(err)
	}
	want := &model.Node{Dir: model.Row, Ratio: 500, A: two(model.Column, 500, "t1.pane", "t3.pane"), B: &model.Node{Pane: "t2.pane"}}
	if got := layoutOf(t, c); !reflect.DeepEqual(got, want) {
		t.Errorf("layout %+v, want t3 under t1 and t2 beside them", got)
	}
}

func TestCloseKillsTheTerminalAndTheLastPaneClosesTheTab(t *testing.T) {
	var sp spawned
	c := dial(t, start(t, api.Options{Spawn: sp.spawn}))
	run(t, c, "make")
	split(t, c, api.SplitParams{Pane: "t1.pane", Dir: "row"})
	if err := c.Call("pane.close", api.PaneCloseParams{Pane: "t2.pane"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := layoutOf(t, c); !reflect.DeepEqual(got, &model.Node{Pane: "t1.pane"}) {
		t.Errorf("layout %+v, want only t1", got)
	}
	if !sp.term(1).ended() {
		t.Error("t2 was not killed")
	}
	sp.term(0).exit(0) // a pane of an exited terminal just closes
	if err := c.Call("pane.close", api.PaneCloseParams{Pane: "t1.pane"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := snapshot(t, c); len(got.Workspaces[0].Tabs) != 0 {
		t.Errorf("tabs %+v, want none", got.Workspaces[0].Tabs)
	}
}

func TestCloseOfAPaneWithLiveChildrenNeedsTheChildrenFlag(t *testing.T) {
	var sp spawned
	c := dial(t, start(t, api.Options{Spawn: sp.spawn}))
	run(t, c, "claude")
	if err := c.Call("run", api.RunParams{Command: []string{"sub"}, Cwd: "/w", Parent: "t1"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call("pane.close", api.PaneCloseParams{Pane: "t1.pane"}, nil); !errors.Is(err, api.ErrHasChildren) {
		t.Fatalf("close with a live child: %v, want has_children", err)
	}
	if sp.term(0).ended() || sp.term(1).ended() {
		t.Fatal("a refused close killed something")
	}
	if err := c.Call("pane.close", api.PaneCloseParams{Pane: "t1.pane", Children: true}, nil); err != nil {
		t.Fatal(err)
	}
	if !sp.term(0).ended() || !sp.term(1).ended() {
		t.Error("close with children left a terminal running")
	}
	if got := ls(t, c); len(got) != 1 || got[0].ID != "t2" || got[0].State != "exited" {
		t.Errorf("ls %+v, want only the exited child t2", got)
	}
}

func TestChangedLayoutSurvivesACoreRestart(t *testing.T) {
	var sp spawned
	t.Chdir(t.TempDir())
	stop := serve(t, api.Options{Spawn: sp.spawn})
	c := dial(t, "core.sock")
	run(t, c, "make")
	split(t, c, api.SplitParams{Pane: "t1.pane", Dir: "row"})
	if err := c.Call("pane.resize", api.PaneResizeParams{Pane: "t1.pane", Dir: "row", Delta: 100}, nil); err != nil {
		t.Fatal(err)
	}
	before := layoutOf(t, c)
	stop()

	serve(t, api.Options{Spawn: sp.spawn})
	got := layoutOf(t, dial(t, "core.sock"))
	if !reflect.DeepEqual(got, before) || got.Ratio != 600 {
		t.Errorf("layout after restart %+v, want %+v", got, before)
	}
}
