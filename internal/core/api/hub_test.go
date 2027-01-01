//go:build unix

package api_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/doctor"
	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

func TestHubMethodsAnswerFromTheirSources(t *testing.T) {
	var asked []string
	c := dial(t, start(t, api.Options{Hub: api.Hub{
		GuardLevels: func(cwd string) api.GuardLevels {
			asked = append(asked, cwd)
			return api.GuardLevels{Rules: []api.GuardRule{{Rule: "rm-rf", Level: "deny", Layer: "project"}}}
		},
		SecretNames: func() ([]string, error) { return []string{"B_KEY", "A_KEY"}, nil },
		RelayStatus: func(cwd string) (json.RawMessage, error) {
			asked = append(asked, "relay:"+cwd)
			return json.RawMessage(`{"enabled":true,"window":233000}`), nil
		},
		Doctor: func() ([]doctor.Result, error) {
			return []doctor.Result{{ID: "links", Status: doctor.OK, Message: "fine"}}, nil
		},
		Notes: func(cwd string) ([]api.Note, bool) {
			asked = append(asked, "notes:"+cwd)
			return []api.Note{{Date: "2026-12-08", Kind: "next", Text: "ship it"}}, true
		},
		Lessons: func() []api.Lesson {
			return []api.Lesson{{Name: "go", Paths: []string{"**/*.go"}, Commands: []string{}, Body: "Run gofmt."}}
		},
		Backups: func() ([]api.Backup, error) {
			return []api.Backup{{ID: "b1", Time: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC), Entries: 3, Origin: "sync", Size: 42, Paths: []string{"/h/.zshrc"}}, {ID: "old", Legacy: true}}, nil
		},
		Sandboxes: func() ([]api.Sandbox, error) {
			return []api.Sandbox{{Name: "try", Root: "/dev/try", Ready: true}}, nil
		},
	}}))

	var g api.GuardLevels
	if err := c.Call("guard.levels", api.CwdParams{Cwd: "/repo"}, &g); err != nil {
		t.Fatal(err)
	}
	if want := (api.GuardLevels{Rules: []api.GuardRule{{Rule: "rm-rf", Level: "deny", Layer: "project"}}}); !reflect.DeepEqual(g, want) || !reflect.DeepEqual(asked[:1], []string{"/repo"}) {
		t.Errorf("guard.levels = %+v asked %q, want %+v for /repo", g, asked, want)
	}
	var s api.SecretNames
	if err := c.Call("secrets.ls", nil, &s); err != nil || !reflect.DeepEqual(s.Names, []string{"A_KEY", "B_KEY"}) {
		t.Errorf("secrets.ls = %+v (%v), want the names sorted", s, err)
	}
	var r map[string]any
	if err := c.Call("relay.status", api.CwdParams{Cwd: "/repo"}, &r); err != nil || r["enabled"] != true || r["window"] != 233000.0 || asked[len(asked)-1] != "relay:/repo" {
		t.Errorf("relay.status = %v (%v) asked %q, want the source's object for /repo", r, err, asked)
	}
	var d []doctor.Result
	if err := c.Call("doctor.run", nil, &d); err != nil || len(d) != 1 || d[0].ID != "links" {
		t.Errorf("doctor.run = %+v (%v), want the source's results", d, err)
	}
	var n json.RawMessage
	if err := c.Call("notes.ls", api.CwdParams{Cwd: "/repo"}, &n); err != nil || string(n) != `[{"date":"2026-12-08","kind":"next","text":"ship it"}]` || asked[len(asked)-1] != "notes:/repo" {
		t.Errorf("notes.ls = %s (%v) asked %q, want the source's notes for /repo", n, err, asked)
	}
	var l json.RawMessage
	if err := c.Call("lessons.ls", nil, &l); err != nil || string(l) != `[{"name":"go","paths":["**/*.go"],"commands":[],"body":"Run gofmt."}]` {
		t.Errorf("lessons.ls = %s (%v), want the source's lessons", l, err)
	}
	var b json.RawMessage
	if err := c.Call("backups.ls", nil, &b); err != nil || string(b) != `[{"id":"b1","time":"2026-12-08T10:00:00Z","entries":3,"pinned":false,"failed":false,"pending":false,"legacy":false,"origin":"sync","size":42,"paths":["/h/.zshrc"]},{"id":"old","time":"0001-01-01T00:00:00Z","entries":0,"pinned":false,"failed":false,"pending":false,"legacy":true}]` {
		t.Errorf("backups.ls = %s (%v), want the source's runs", b, err)
	}
	var sb json.RawMessage
	if err := c.Call("dev.ls", nil, &sb); err != nil || string(sb) != `[{"name":"try","root":"/dev/try","ready":true}]` {
		t.Errorf("dev.ls = %s (%v), want the source's sandboxes", sb, err)
	}
}

func TestHubNotesNeedACwdInsideARepo(t *testing.T) {
	c := dial(t, start(t, api.Options{Hub: api.Hub{
		Notes: func(cwd string) ([]api.Note, bool) { return nil, cwd == "/repo" },
	}}))
	for _, p := range []any{nil, api.CwdParams{Cwd: "/elsewhere"}} {
		if err := c.Call("notes.ls", p, nil); !errors.Is(err, api.ErrBadRequest) {
			t.Errorf("notes.ls(%v): %v, want bad_request", p, err)
		}
	}
	var raw json.RawMessage
	if err := c.Call("notes.ls", api.CwdParams{Cwd: "/repo"}, &raw); err != nil || string(raw) != `[]` {
		t.Errorf("notes.ls in a repo without notes = %s (%v), want []", raw, err)
	}
}

func TestHubReadsRefuseARelativeCwd(t *testing.T) {
	c := dial(t, start(t, api.Options{Hub: api.Hub{
		GuardLevels: func(string) api.GuardLevels { return api.GuardLevels{} },
		RelayStatus: func(string) (json.RawMessage, error) { return json.RawMessage(`{}`), nil },
	}}))
	for _, m := range []string{"guard.levels", "relay.status", "relay.log", "notes.ls"} {
		if err := c.Call(m, api.CwdParams{Cwd: "repo"}, nil); !errors.Is(err, api.ErrBadRequest) {
			t.Errorf("%s with a relative cwd: %v, want bad_request", m, err)
		}
	}
}

func TestHubMethodsWithoutASourceAnswerEmpty(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	for method, want := range map[string]string{
		"guard.levels": `{"rules":[]}`,
		"secrets.ls":   `{"names":[]}`,
		"relay.status": `{}`,
		"doctor.run":   `[]`,
		"lessons.ls":   `[]`,
		"backups.ls":   `[]`,
		"dev.ls":       `[]`,
	} {
		var raw json.RawMessage
		if err := c.Call(method, nil, &raw); err != nil || string(raw) != want {
			t.Errorf("%s = %s (%v), want %s", method, raw, err, want)
		}
	}
}

func TestHubUpdateCheckReportsTheBuildAndTheCachedNotice(t *testing.T) {
	checked := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)
	var asked string
	c := dial(t, start(t, api.Options{Build: "0.7.0", Hub: api.Hub{
		Update: func(current string) (string, time.Time) {
			asked = current
			return "0.8.0", checked
		},
	}}))
	var raw json.RawMessage
	if err := c.Call("update.check", nil, &raw); err != nil || string(raw) != `{"current":"0.7.0","latest":"0.8.0","channel":"stable","checked":"2026-12-18T09:30:00Z"}` || asked != "0.7.0" {
		t.Errorf("update.check = %s (%v) asked %q, want the build, the cached latest and the stamp", raw, err, asked)
	}
}

func TestHubHooksAnswerTheSourcesHooksForCwd(t *testing.T) {
	var asked []string
	c := dial(t, start(t, api.Options{Hub: api.Hub{
		Hooks: func(cwd string) []api.Hook {
			asked = append(asked, cwd)
			return []api.Hook{{Event: "PreToolUse", Matcher: "Bash", Type: "command", Command: "aval hook guard", Source: "user"}}
		},
	}}))
	var raw json.RawMessage
	if err := c.Call("hooks.ls", api.CwdParams{Cwd: "/repo"}, &raw); err != nil || string(raw) != `[{"event":"PreToolUse","matcher":"Bash","type":"command","command":"aval hook guard","source":"user"}]` || !reflect.DeepEqual(asked, []string{"/repo"}) {
		t.Errorf("hooks.ls = %s (%v) asked %q, want the source's hooks for /repo", raw, err, asked)
	}
	if err := c.Call("hooks.ls", api.CwdParams{Cwd: "repo"}, nil); !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("hooks.ls with a relative cwd: %v, want bad_request", err)
	}
}

func TestHubUpdateAndHooksWithoutASourceAnswerEmpty(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	for method, want := range map[string]string{
		"update.check":   `{"current":"dev","channel":"dev"}`,
		"hooks.ls":       `[]`,
		"history.search": `{"rows":[],"more":false}`,
	} {
		var raw json.RawMessage
		if err := c.Call(method, nil, &raw); err != nil || string(raw) != want {
			t.Errorf("%s = %s (%v), want %s", method, raw, err, want)
		}
	}
}

func TestHelloCarriesTheStartTimeOfTheCore(t *testing.T) {
	before := time.Now().Truncate(time.Second)
	sock := start(t, api.Options{})
	after := time.Now()
	var first, second api.Hello
	if err := dial(t, sock).Call("hello", api.Hello{Version: api.Version}, &first); err != nil {
		t.Fatal(err)
	}
	if err := dial(t, sock).Call("hello", api.Hello{Version: api.Version}, &second); err != nil {
		t.Fatal(err)
	}
	if first.Started.Before(before) || first.Started.After(after) || !first.Started.Equal(second.Started) {
		t.Errorf("hello.started = %v then %v, want one time between %v and %v", first.Started, second.Started, before, after)
	}
}

func TestSecretsLsWithCwdGivesEachEntryItsState(t *testing.T) {
	var asked string
	c := dial(t, start(t, api.Options{Hub: api.Hub{
		SecretNames: func() ([]string, error) { return []string{"app-db", "old"}, nil },
		SecretManifest: func(cwd string) ([]secrets.Entry, error) {
			asked = cwd
			return []secrets.Entry{{Var: "DB", Name: "app-db", Env: "prod"}, {Var: "K", Name: "app-k", Pending: "deploy"}}, nil
		},
	}}))
	var s api.SecretNames
	if err := c.Call("secrets.ls", api.CwdParams{Cwd: "/repo"}, &s); err != nil {
		t.Fatal(err)
	}
	want := []api.SecretEntry{
		{Name: "app-db", Var: "DB", Env: "prod", State: "stored"},
		{Name: "app-k", Var: "K", State: "pending", Reason: "deploy"},
	}
	if !reflect.DeepEqual(s.Entries, want) || asked != "/repo" {
		t.Errorf("entries = %+v asked %q, want %+v for /repo", s.Entries, asked, want)
	}
	s = api.SecretNames{}
	if err := c.Call("secrets.ls", nil, &s); err != nil || s.Entries != nil {
		t.Errorf("without cwd: %+v (%v), want no entries", s, err)
	}
}

func TestRelayNoteSetSwitchesTheSourceAndAnswersTheNote(t *testing.T) {
	var got []bool
	c := dial(t, start(t, api.Options{Hub: api.Hub{RelayNoteSet: func(on bool) (string, error) {
		got = append(got, on)
		if on {
			return "on", nil
		}
		return "off", nil
	}}}))
	var r api.RelayNote
	if err := c.Call("relay.note.set", api.RelayNoteParams{On: new(true)}, &r); err != nil || r.Note != "on" {
		t.Errorf("relay.note.set on = %+v (%v), want note on", r, err)
	}
	if err := c.Call("relay.note.set", map[string]any{}, nil); !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("relay.note.set without on: %v, want bad_request", err)
	}
	if len(got) != 1 || !got[0] {
		t.Errorf("source got %v, want one switch on", got)
	}
	if err := dial(t, start(t, api.Options{})).Call("relay.note.set", api.RelayNoteParams{On: new(false)}, nil); !errors.Is(err, api.ErrInternal) {
		t.Errorf("relay.note.set with no source: %v, want internal", err)
	}
}

func TestGuardWhyAnswersFromItsSourceAndRefusesBadParams(t *testing.T) {
	var asked [2]string
	c := dial(t, start(t, api.Options{Hub: api.Hub{
		GuardWhy: func(cwd, command string) api.GuardWhy {
			asked = [2]string{cwd, command}
			return api.GuardWhy{Decision: "deny", Rule: "env-dump", Level: "deny", Layer: "built-in"}
		},
	}}))
	var got api.GuardWhy
	if err := c.Call("guard.why", api.GuardWhyParams{Cwd: "/repo", Command: "env"}, &got); err != nil || got.Decision != "deny" || asked != [2]string{"/repo", "env"} {
		t.Errorf("guard.why = %+v (%v) asked %q, want deny for /repo env", got, err, asked)
	}
	for _, p := range []api.GuardWhyParams{{Command: ""}, {Cwd: "rel", Command: "ls"}} {
		if err := c.Call("guard.why", p, nil); !errors.Is(err, api.ErrBadRequest) {
			t.Errorf("guard.why(%+v) = %v, want bad_request", p, err)
		}
	}
}

func TestHistorySearchAnswersFromItsSourceAndRefusesBadParams(t *testing.T) {
	var asked api.HistoryParams
	last := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	c := dial(t, start(t, api.Options{Hub: api.Hub{
		History: func(p api.HistoryParams) api.History {
			asked = p
			return api.History{Rows: []api.HistoryRow{{ID: "a", Agent: "claude", Cwd: "/w/app", Project: "app", Excerpt: "fix it", Last: last, Resume: "cd /w/app && claude --resume a", Here: true}}, More: true}
		},
	}}))
	var raw json.RawMessage
	const want = `{"rows":[{"id":"a","agent":"claude","cwd":"/w/app","project":"app","excerpt":"fix it","last":"2026-12-01T10:00:00Z","resume":"cd /w/app \u0026\u0026 claude --resume a","here":true}],"more":true}`
	if err := c.Call("history.search", nil, &raw); err != nil || string(raw) != want {
		t.Errorf("history.search = %s (%v), want %s", raw, err, want)
	}
	if want := (api.HistoryParams{Limit: api.HistoryLimit}); asked != want {
		t.Errorf("asked %+v, want %+v", asked, want)
	}
	full := api.HistoryParams{Query: "hook", Cwd: "/w/app", Limit: api.HistoryLimitMax, Before: last}
	if err := c.Call("history.search", full, nil); err != nil || asked != full {
		t.Errorf("asked %+v (%v), want %+v", asked, err, full)
	}
	for _, p := range []map[string]any{{"cwd": "rel"}, {"limit": -1}, {"limit": api.HistoryLimitMax + 1}, {"before": "yesterday"}} {
		if err := c.Call("history.search", p, nil); !errors.Is(err, api.ErrBadRequest) {
			t.Errorf("history.search(%v) = %v, want bad_request", p, err)
		}
	}
}
