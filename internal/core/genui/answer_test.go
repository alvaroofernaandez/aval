//go:build unix

package genui_test

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

// desktop is a client that answers panels as they are shown.
type desktop struct {
	t    *testing.T
	sock string
	sub  *client.Conn
	cmd  *client.Conn
}

func newDesktop(t *testing.T, sock string) *desktop {
	t.Helper()
	d := &desktop{t: t, sock: sock}
	var err error
	if d.sub, err = client.Dial(sock); err != nil {
		t.Fatal(err)
	}
	if d.cmd, err = client.Dial(sock); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.sub.Close(); d.cmd.Close() })
	if err := d.sub.Subscribe(); err != nil {
		t.Fatal(err)
	}
	return d
}

// shown waits for the next panel the core shows.
func (d *desktop) shown() api.UIPanel {
	d.t.Helper()
	for {
		e, err := d.sub.Next()
		if err != nil {
			d.t.Fatal(err)
		}
		if e.Event == api.EvUIShown {
			return *e.UI
		}
	}
}

func (d *desktop) answer(p api.UIPanel, answer string) error {
	return d.cmd.Call("ui.answer", api.AnswerParams{ID: p.ID, Rev: p.Rev, Answer: json.RawMessage(answer)}, nil)
}

func TestAPanelCarriesTheTerminalTheAgentRunsIn(t *testing.T) {
	t.Chdir(t.TempDir())
	s, err := api.Listen(api.Options{StateDir: "state", Socket: "core.sock", Spawn: api.Exec})
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve()
	t.Cleanup(func() { s.Close() })
	d := newDesktop(t, "core.sock")
	var run api.RunResult
	if err := d.cmd.Call("run", api.RunParams{Command: []string{"sleep", "30"}, Cwd: t.TempDir()}, &run); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.cmd.Call("kill", api.KillParams{ID: run.ID}, nil) })
	t.Setenv("AVAL_TERMINAL", run.ID)
	a := newAgent(t, "core.sock")
	a.send("tools/call", map[string]any{"name": "aval_ui", "arguments": map[string]any{"kind": "form", "payload": map[string]any{"fields": []any{map[string]any{"name": "env", "type": "text"}}}}})
	p := d.shown()
	if err := d.answer(p, `{"env":"prod"}`); err != nil {
		t.Fatal(err)
	}
	a.recv()
	if p.Terminal != run.ID {
		t.Errorf("shown terminal %q, want %q", p.Terminal, run.ID)
	}
}

func TestAFormAnswerReachesTheAgent(t *testing.T) {
	sock := core(t)
	d := newDesktop(t, sock)
	a := newAgent(t, sock)
	args := map[string]any{"kind": "form", "payload": map[string]any{"fields": []any{map[string]any{"name": "env", "type": "text"}}}}
	a.send("tools/call", map[string]any{"name": "aval_ui", "arguments": args})
	p := d.shown()
	if p.Kind != "form" {
		t.Fatalf("shown %+v, want a form", p)
	}
	if err := d.answer(p, `{"env":"prod"}`); err != nil {
		t.Fatal(err)
	}
	r := a.result(a.recv())
	var got struct {
		ID     string          `json:"id"`
		Rev    int             `json:"rev"`
		Answer json.RawMessage `json:"answer"`
	}
	if err := json.Unmarshal([]byte(r.text()), &got); err != nil || r.IsError || got.ID != p.ID || got.Rev != 1 || string(got.Answer) != `{"env":"prod"}` {
		t.Errorf("tool result %q (error %v): %+v, %v; want panel %s answered", r.text(), r.IsError, got, err, p.ID)
	}
}

func TestAnAnswerToAStalePanelIsStale(t *testing.T) {
	sock := core(t)
	d := newDesktop(t, sock)
	first, second := newAgent(t, sock), newAgent(t, sock)
	args := map[string]any{"kind": "checklist", "payload": map[string]any{"title": "plan", "items": []any{}}}
	first.send("tools/call", map[string]any{"name": "aval_ui", "arguments": args})
	p := d.shown()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // the agent that shows the panel again waits for the answer to rev 2
		defer wg.Done()
		args["id"] = p.ID
		second.call(args)
	}()
	if again := d.shown(); again.Rev != 2 {
		t.Fatalf("shown again at rev %d, want 2", again.Rev)
	}
	if err := d.answer(p, `{}`); !errors.Is(err, api.ErrStale) {
		t.Errorf("answer to rev 1 = %v, want stale", err)
	}
	if r := first.result(first.recv()); !r.IsError || !strings.Contains(r.text(), "stale") {
		t.Errorf("the first agent got %q (error %v), want a stale error", r.text(), r.IsError)
	}
	if err := d.answer(api.UIPanel{ID: p.ID, Rev: 2}, `{"done":true}`); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
}
