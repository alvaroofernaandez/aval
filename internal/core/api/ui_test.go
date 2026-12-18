//go:build unix

package api_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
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

func TestUILsListsThePanelsInCreationOrder(t *testing.T) {
	sock := start(t, api.Options{})
	agent, desktop := dial(t, sock), dial(t, sock)
	ls := func() []api.UIListItem {
		t.Helper()
		var got []api.UIListItem
		if err := desktop.Call("ui.ls", nil, &got); err != nil {
			t.Fatalf("ui.ls: %v", err)
		}
		return got
	}
	if got := ls(); len(got) != 0 {
		t.Fatalf("ui.ls with no panel = %+v, want none", got)
	}
	a := show(t, agent, "", `{"n":"a"}`)
	b := show(t, agent, "", `{"n":"b"}`)
	got := ls()
	want := []api.UIListItem{
		{ID: a.ID, Kind: "form", Rev: 1, Payload: json.RawMessage(`{"n":"a"}`)},
		{ID: b.ID, Kind: "form", Rev: 1, Payload: json.RawMessage(`{"n":"b"}`)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ui.ls = %+v, want %+v", got, want)
	}
	if err := desktop.Call("ui.answer", api.AnswerParams{ID: a.ID, Rev: 1, Answer: json.RawMessage(`{}`)}, nil); err != nil {
		t.Fatal(err)
	}
	if got := ls(); !got[0].Answered || got[1].Answered {
		t.Errorf("answered = %v %v, want true false", got[0].Answered, got[1].Answered)
	}
	show(t, agent, a.ID, `{"n":"a2"}`)
	got = ls()
	if len(got) != 2 || got[0].ID != a.ID || got[0].Rev != 2 || got[0].Answered || string(got[0].Payload) != `{"n":"a2"}` {
		t.Errorf("after a re-show ui.ls = %+v, want %s at rev 2, unanswered, still first", got, a.ID)
	}
}

func TestAPanelNamesTheCallersTerminalWhileItLives(t *testing.T) {
	fs := &fakes{}
	sock := start(t, api.Options{Spawn: fs.spawn})
	c := dial(t, sock)
	var run api.RunResult
	if err := c.Call("run", api.RunParams{Command: []string{"claude"}, Cwd: "/w"}, &run); err != nil {
		t.Fatal(err)
	}
	if env := fs.term(0).env; !slices.Contains(env, "AVAL_TERMINAL="+run.ID) {
		t.Errorf("terminal env = %v, want AVAL_TERMINAL=%s", env, run.ID)
	}
	sub := dial(t, sock)
	if err := sub.Subscribe(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ asked, want string }{{run.ID, run.ID}, {"gone", ""}, {"", ""}} {
		var r api.ShowResult
		if err := c.Call("ui.show", api.ShowParams{Kind: "form", Payload: json.RawMessage(`{}`), Terminal: tc.asked}, &r); err != nil {
			t.Fatal(err)
		}
		var e api.Event
		for e.Event != api.EvUIShown {
			var err error
			if e, err = sub.Next(); err != nil {
				t.Fatal(err)
			}
		}
		var ls []api.UIListItem
		if err := c.Call("ui.ls", nil, &ls); err != nil {
			t.Fatal(err)
		}
		if e.UI.Terminal != tc.want || ls[len(ls)-1].Terminal != tc.want {
			t.Errorf("ui.show terminal %q: shown %q, ui.ls %q, want %q", tc.asked, e.UI.Terminal, ls[len(ls)-1].Terminal, tc.want)
		}
	}
}
