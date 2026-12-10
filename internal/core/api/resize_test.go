//go:build unix

package api_test

import (
	"errors"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

func TestResizeTellsTheTerminalItsSize(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	id := run(t, c, "sh")
	if err := c.Call("resize", api.ResizeParams{ID: id, Cols: 90, Rows: 25}, nil); err != nil {
		t.Fatalf("resize: %v", err)
	}
	if got, want := fs.term(0).sized(), (api.Size{Rows: 25, Cols: 90}); got != want {
		t.Errorf("size = %+v, want %+v", got, want)
	}
}

func TestResizeLeavesOtherTerminalsAlone(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	run(t, c, "sh")
	second := run(t, c, "sh")
	if err := c.Call("resize", api.ResizeParams{ID: second, Cols: 90, Rows: 25}, nil); err != nil {
		t.Fatalf("resize: %v", err)
	}
	if got := fs.term(0).sized(); got != (api.Size{}) {
		t.Errorf("first terminal size = %+v, want it untouched", got)
	}
}

func TestResizeErrors(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	id := run(t, c, "sh")
	gone := run(t, c, "sh")
	fs.term(1).exit(0)
	tests := []struct {
		name string
		p    api.ResizeParams
		want *api.Error
	}{
		{"unknown terminal", api.ResizeParams{ID: "t9", Cols: 80, Rows: 24}, api.ErrNotFound},
		{"exited terminal", api.ResizeParams{ID: gone, Cols: 80, Rows: 24}, api.ErrNotRunning},
		{"cols missing", api.ResizeParams{ID: id, Rows: 24}, api.ErrBadRequest},
		{"rows missing", api.ResizeParams{ID: id, Cols: 80}, api.ErrBadRequest},
		{"cols too big", api.ResizeParams{ID: id, Cols: 65536, Rows: 24}, api.ErrBadRequest},
		{"rows negative", api.ResizeParams{ID: id, Cols: 80, Rows: -1}, api.ErrBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := c.Call("resize", tt.p, nil); !errors.Is(err, tt.want) {
				t.Errorf("resize: %v, want %v", err, tt.want)
			}
		})
	}
	if got := fs.term(0).sized(); got != (api.Size{}) {
		t.Errorf("a refused resize changed the size to %+v", got)
	}
}

func TestRunStartsAtTheSizeAsked(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	var r api.RunResult
	if err := c.Call("run", api.RunParams{Command: []string{"sh"}, Cwd: "/w", Cols: 100, Rows: 30}, &r); err != nil {
		t.Fatalf("run: %v", err)
	}
	if got, want := fs.term(0).sized(), (api.Size{Rows: 30, Cols: 100}); got != want {
		t.Errorf("size = %+v, want %+v", got, want)
	}
}

func TestRunNeedsBothCellsOrNone(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	for _, p := range []api.RunParams{
		{Command: []string{"sh"}, Cols: 100},
		{Command: []string{"sh"}, Rows: 30},
		{Command: []string{"sh"}, Cols: 70000, Rows: 30},
	} {
		if err := c.Call("run", p, nil); !errors.Is(err, api.ErrBadRequest) {
			t.Errorf("run %+v: %v, want ErrBadRequest", p, err)
		}
	}
	if got := len(ls(t, c)); got != 0 {
		t.Errorf("%d terminals after refused runs, want 0", got)
	}
}
