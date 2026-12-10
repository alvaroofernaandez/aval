//go:build unix

package api_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
	"github.com/alvaroofernaandez/aval/internal/core/model"
)

func snapshot(t *testing.T, c *client.Conn) api.ModelResult {
	t.Helper()
	var r api.ModelResult
	if err := c.Call("model", nil, &r); err != nil {
		t.Fatalf("model: %v", err)
	}
	return r
}

func TestModelReturnsTheWorkspacesTabsLayoutAndPanes(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	if got := snapshot(t, c); got.Seq != 0 || got.Workspaces == nil || len(got.Workspaces) != 0 {
		t.Fatalf("empty core: %+v, want seq 0 and no workspaces", got)
	}
	run(t, c, "go", "test")
	want := api.ModelResult{Seq: 3, Workspaces: []api.WorkspaceInfo{{ID: "bg", Name: "background", Tabs: []api.TabInfo{{
		ID: "t1.tab", Name: "go test", Layout: &model.Node{Pane: "t1.pane"},
		Panes: map[string]api.PaneInfo{"t1.pane": {ID: "t1", Cwd: "/w", Command: []string{"go", "test"}, State: "alive", NoRestart: true}},
	}}}}}
	if got := snapshot(t, c); !reflect.DeepEqual(got, want) {
		t.Errorf("model\n got %+v\nwant %+v", got, want)
	}
}

func TestModelHasNoTailAndFitsOneLineWith100Terminals(t *testing.T) {
	var fs fakes
	sock := start(t, api.Options{Spawn: fs.spawn})
	c := dial(t, sock)
	for i := range 100 {
		run(t, c, "sh")
		fs.term(i).sink.Output(bytes.Repeat([]byte("x"), model.TailMax))
		fs.term(i).exit(1)
	}
	var raw json.RawMessage
	if err := c.Call("model", nil, &raw); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(`"tail"`)) {
		t.Error("the model result has a tail key")
	}
	if len(raw) >= api.MaxLine {
		t.Errorf("the model result is %d bytes, want under %d", len(raw), api.MaxLine)
	}
}

func TestModelChangedCarriesTheSeqAfterTheSnapshotsSeq(t *testing.T) {
	var fs fakes
	sock := start(t, api.Options{Spawn: fs.spawn})
	sub := dial(t, sock)
	if err := sub.Subscribe(); err != nil {
		t.Fatal(err)
	}
	c := dial(t, sock)
	before := snapshot(t, c).Seq
	run(t, c, "sh") // a workspace, a tab and the state: three events
	for i := range uint64(3) {
		e, err := sub.Next()
		if err != nil || e.Event != api.EvModel {
			t.Fatalf("event %d: %+v, %v, want model.changed", i, e, err)
		}
		if want := before + 1 + i; e.Change.Seq != want {
			t.Errorf("event %d (%s) has change.seq %d, want %d", i, e.Change.Op, e.Change.Seq, want)
		}
	}
	if got := snapshot(t, c).Seq; got != before+3 {
		t.Errorf("model seq %d, want %d", got, before+3)
	}
}
