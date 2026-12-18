//go:build unix

package api_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/doctor"
)

func TestHubMethodsAnswerFromTheirSources(t *testing.T) {
	var asked []string
	c := dial(t, start(t, api.Options{Hub: api.Hub{
		GuardLevels: func(cwd string) []api.GuardRule {
			asked = append(asked, cwd)
			return []api.GuardRule{{Rule: "rm-rf", Level: "deny", Layer: "project"}}
		},
		SecretNames: func() ([]string, error) { return []string{"B_KEY", "A_KEY"}, nil },
		RelayStatus: func() (json.RawMessage, error) { return json.RawMessage(`{"enabled":true,"window":233000}`), nil },
		Doctor: func() ([]doctor.Result, error) {
			return []doctor.Result{{ID: "links", Status: doctor.OK, Message: "fine"}}, nil
		},
	}}))

	var g api.GuardLevels
	if err := c.Call("guard.levels", api.GuardLevelsParams{Cwd: "/repo"}, &g); err != nil {
		t.Fatal(err)
	}
	if want := (api.GuardLevels{Rules: []api.GuardRule{{Rule: "rm-rf", Level: "deny", Layer: "project"}}}); !reflect.DeepEqual(g, want) || !reflect.DeepEqual(asked, []string{"/repo"}) {
		t.Errorf("guard.levels = %+v asked %q, want %+v for /repo", g, asked, want)
	}
	var s api.SecretNames
	if err := c.Call("secrets.ls", nil, &s); err != nil || !reflect.DeepEqual(s.Names, []string{"A_KEY", "B_KEY"}) {
		t.Errorf("secrets.ls = %+v (%v), want the names sorted", s, err)
	}
	var r map[string]any
	if err := c.Call("relay.status", nil, &r); err != nil || r["enabled"] != true || r["window"] != 233000.0 {
		t.Errorf("relay.status = %v (%v), want the source's object", r, err)
	}
	var d []doctor.Result
	if err := c.Call("doctor.run", nil, &d); err != nil || len(d) != 1 || d[0].ID != "links" {
		t.Errorf("doctor.run = %+v (%v), want the source's results", d, err)
	}
}

func TestGuardLevelsRefusesARelativeCwd(t *testing.T) {
	c := dial(t, start(t, api.Options{Hub: api.Hub{GuardLevels: func(string) []api.GuardRule { return nil }}}))
	err := c.Call("guard.levels", api.GuardLevelsParams{Cwd: "repo"}, nil)
	if !errors.Is(err, api.ErrBadRequest) {
		t.Fatalf("guard.levels with a relative cwd: %v, want bad_request", err)
	}
}

func TestHubMethodsWithoutASourceAnswerEmpty(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	for method, want := range map[string]string{
		"guard.levels": `{"rules":[]}`,
		"secrets.ls":   `{"names":[]}`,
		"relay.status": `{}`,
		"doctor.run":   `[]`,
	} {
		var raw json.RawMessage
		if err := c.Call(method, nil, &raw); err != nil || string(raw) != want {
			t.Errorf("%s = %s (%v), want %s", method, raw, err, want)
		}
	}
}
