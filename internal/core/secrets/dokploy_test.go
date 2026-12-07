package secrets

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// fakeDokploy behaves like the two Dokploy routes aval calls (ADR 0014): it
// stores what saveEnvironment sends, replacing the whole env as Dokploy does.
type fakeDokploy struct {
	app      map[string]any // the application.one response
	saved    map[string]any // the last saveEnvironment body
	keys     []string       // x-api-key of every request
	saveCode int            // status of saveEnvironment; 0 is 200
}

func (f *fakeDokploy) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.keys = append(f.keys, r.Header.Get("x-api-key"))
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/application.one" && r.URL.Query().Get("applicationId") == "app-1":
			_ = json.NewEncoder(w).Encode(f.app)
		case r.Method == http.MethodPost && r.URL.Path == "/api/application.saveEnvironment":
			if f.saveCode != 0 {
				w.WriteHeader(f.saveCode)
				_, _ = w.Write([]byte("echo of the request"))
				return
			}
			f.saved = map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&f.saved)
			_, _ = w.Write([]byte("{}"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func dokployApp() map[string]any {
	return map[string]any{"applicationId": "app-1", "name": "web", "env": "OTHER=keep\nAPI=old\n# a note",
		"buildArgs": "B=1", "buildSecrets": nil, "createEnvFile": false}
}

func pushRig(t *testing.T) (*Memory, []Entry) {
	t.Helper()
	s := NewMemory()
	_ = s.Set("api.key", "v-api")
	_ = s.Set("new.key", "v-new")
	return s, []Entry{{Var: "API", Name: "api.key"}, {Var: "NEW", Name: "new.key"}}
}

func TestPushDokployMergesIntoTheExistingEnv(t *testing.T) {
	f := &fakeDokploy{app: dokployApp()}
	url := f.start(t)
	s, es := pushRig(t)
	got, err := PushDokploy(s, es, Dokploy{URL: url + "/", App: "app-1", Key: "k-1"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"API", "NEW"}; !slices.Equal(got, want) {
		t.Errorf("pushed = %v, want %v", got, want)
	}
	want := map[string]any{"applicationId": "app-1", "env": "OTHER=keep\nAPI=v-api\n# a note\nNEW=v-new",
		"buildArgs": "B=1", "buildSecrets": nil, "createEnvFile": false}
	gotJSON, _ := json.Marshal(f.saved)
	wantJSON, _ := json.Marshal(want)
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("saved = %s\nwant    %s", gotJSON, wantJSON)
	}
	if !slices.Equal(f.keys, []string{"k-1", "k-1"}) {
		t.Errorf("x-api-key per request = %v, want k-1 on both", f.keys)
	}
}

func TestPushDokployRefusesBeforeWriting(t *testing.T) {
	wrongApp := dokployApp()
	wrongApp["applicationId"] = "other"
	noEnv := dokployApp()
	delete(noEnv, "env")
	cases := []struct {
		name string
		app  map[string]any
		url  string // empty: the fake
		set  map[string]string
		want error
	}{
		{name: "plain http to a remote host", url: "http://dokploy.example.com", want: ErrInsecureURL},
		{name: "another app answers", app: wrongApp, want: ErrUnexpectedResponse},
		{name: "no env field", app: noEnv, want: ErrUnexpectedResponse},
		{name: "a missing secret", app: dokployApp(), set: map[string]string{}, want: ErrNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeDokploy{app: c.app}
			url := c.url
			if url == "" {
				url = f.start(t)
			}
			s, es := pushRig(t)
			if c.set != nil {
				s = NewMemory()
				for k, v := range c.set {
					_ = s.Set(k, v)
				}
			}
			if _, err := PushDokploy(s, es, Dokploy{URL: url, App: "app-1", Key: "k"}); !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
			if f.saved != nil {
				t.Errorf("saveEnvironment was called with %v", f.saved)
			}
		})
	}
}

func TestPushDokployFailureCarriesTheStatusOnly(t *testing.T) {
	f := &fakeDokploy{app: dokployApp(), saveCode: http.StatusInternalServerError}
	url := f.start(t)
	s, es := pushRig(t)
	_, err := PushDokploy(s, es, Dokploy{URL: url, App: "app-1", Key: "k"})
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusInternalServerError || he.Step != "application.saveEnvironment" {
		t.Fatalf("err = %v, want *HTTPError{application.saveEnvironment 500}", err)
	}
}

func TestPushDokployLineBreakNamesTheVar(t *testing.T) {
	s, es := pushRig(t)
	_ = s.Set("new.key", "a\r\nb")
	_, err := PushDokploy(s, es, Dokploy{URL: "https://d.example.com", App: "app-1", Key: "k"})
	var lb *LineBreakError
	if !errors.As(err, &lb) || lb.Var != "NEW" {
		t.Errorf("err = %v, want *LineBreakError naming NEW", err)
	}
}

// A redirect would carry x-api-key to wherever it points.
func TestPushDokployFollowsNoRedirect(t *testing.T) {
	var reached bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	t.Cleanup(target.Close)
	srv := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusFound))
	t.Cleanup(srv.Close)
	s, es := pushRig(t)
	_, err := PushDokploy(s, es, Dokploy{URL: srv.URL, App: "app-1", Key: "k"})
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusFound || reached {
		t.Errorf("err = %v, reached = %v; want *HTTPError 302 and no request to the target", err, reached)
	}
}
