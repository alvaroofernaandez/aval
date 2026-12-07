//go:build unix

package api_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

func show(t *testing.T, c *client.Conn, id string, payload string) api.ShowResult {
	t.Helper()
	var r api.ShowResult
	p := api.ShowParams{ID: id, Kind: "form", Payload: json.RawMessage(payload)}
	if err := c.Call("ui.show", p, &r); err != nil {
		t.Fatalf("ui.show: %v", err)
	}
	return r
}

type waited struct {
	res api.UIWaitResult
	err error
}

// waitAsync waits for the answer to rev of panel id on its own connection.
func waitAsync(t *testing.T, sock, id string, rev int) <-chan waited {
	t.Helper()
	c := dial(t, sock)
	out := make(chan waited, 1)
	go func() {
		var w waited
		w.err = c.Call("ui.wait", api.UIWaitParams{ID: id, Rev: rev}, &w.res)
		out <- w
	}()
	return out
}

func TestAnAnswerReachesTheWaiter(t *testing.T) {
	sock := start(t, api.Options{})
	agent, desktop := dial(t, sock), dial(t, sock)
	r := show(t, agent, "", `{"fields":["name"]}`)
	if r.ID == "" || r.Rev != 1 {
		t.Fatalf("show = %+v, want an id and rev 1", r)
	}
	got := waitAsync(t, sock, r.ID, r.Rev)
	if err := desktop.Call("ui.answer", api.AnswerParams{ID: r.ID, Rev: r.Rev, Answer: json.RawMessage(`{"name":"ana"}`)}, nil); err != nil {
		t.Fatal(err)
	}
	w := <-got
	if w.err != nil || string(w.res.Answer) != `{"name":"ana"}` {
		t.Errorf("wait = %s, %v; want the answer", w.res.Answer, w.err)
	}
}

func TestAnAnswerToAShownAgainPanelIsStale(t *testing.T) {
	sock := start(t, api.Options{})
	agent, desktop := dial(t, sock), dial(t, sock)
	r := show(t, agent, "", `{"v":1}`)
	got := waitAsync(t, sock, r.ID, r.Rev)
	if again := show(t, agent, r.ID, `{"v":2}`); again.ID != r.ID || again.Rev != 2 {
		t.Fatalf("show again = %+v, want %s rev 2", again, r.ID)
	}
	err := desktop.Call("ui.answer", api.AnswerParams{ID: r.ID, Rev: 1, Answer: json.RawMessage(`{}`)}, nil)
	if !errors.Is(err, api.ErrStale) {
		t.Errorf("answer to rev 1 = %v, want stale", err)
	}
	if w := <-got; !errors.Is(w.err, api.ErrStale) {
		t.Errorf("wait on rev 1 = %v, want stale", w.err)
	}
}

func TestAnAnswerBeforeTheWaitIsKept(t *testing.T) {
	sock := start(t, api.Options{})
	c := dial(t, sock)
	r := show(t, c, "", `{}`)
	if err := c.Call("ui.answer", api.AnswerParams{ID: r.ID, Rev: 1, Answer: json.RawMessage(`true`)}, nil); err != nil {
		t.Fatal(err)
	}
	var res api.UIWaitResult
	if err := c.Call("ui.wait", api.UIWaitParams{ID: r.ID, Rev: 1}, &res); err != nil || string(res.Answer) != "true" {
		t.Errorf("wait = %s, %v; want true", res.Answer, err)
	}
}

func TestAnUnknownPanelAndAMissingKindAreRefused(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	err := c.Call("ui.answer", api.AnswerParams{ID: "u9", Rev: 1, Answer: json.RawMessage(`1`)}, nil)
	if !errors.Is(err, api.ErrNotFound) {
		t.Errorf("answer to an unknown panel = %v, want not_found", err)
	}
	err = c.Call("ui.show", api.ShowParams{Payload: json.RawMessage(`{}`)}, nil)
	if !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("show without a kind = %v, want bad_request", err)
	}
}

func TestSubscribersSeeTheShownPanel(t *testing.T) {
	sock := start(t, api.Options{})
	sub := dial(t, sock)
	if err := sub.Subscribe(); err != nil {
		t.Fatal(err)
	}
	r := show(t, dial(t, sock), "", `{"a":1}`)
	e, err := sub.Next()
	if err != nil {
		t.Fatal(err)
	}
	if e.Event != api.EvUIShown || e.UI == nil || e.UI.ID != r.ID || e.UI.Rev != 1 || e.UI.Kind != "form" || string(e.UI.Payload) != `{"a":1}` {
		t.Errorf("event = %+v (ui %+v), want ui.shown of %s", e, e.UI, r.ID)
	}
}
