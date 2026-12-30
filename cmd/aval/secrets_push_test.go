package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

const otherSentinel = "tok-SENTINEL-456"

// dokployFake answers application.one for app-1 and records the env that
// saveEnvironment receives; fail makes saveEnvironment echo its body with a 500.
func dokployFake(t *testing.T, fail bool) (url string, saved *string, calls *int) {
	t.Helper()
	saved, calls = new(string), new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		if r.URL.Path == "/api/application.one" {
			fmt.Fprint(w, `{"applicationId":"app-1","env":"KEEP=1","buildArgs":null,"buildSecrets":null,"createEnvFile":true}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write(b)
			return
		}
		var body struct{ Env string }
		_ = json.Unmarshal(b, &body)
		*saved = body.Env
	}))
	t.Cleanup(srv.Close)
	return srv.URL, saved, calls
}

func pushRig(t *testing.T) *manifestRig {
	r := newManifestRig(t)
	r.writeManifest(t, "API=api.key\n")
	_ = r.store.Set("api.key", sentinel)
	_ = r.store.Set("DOKPLOY_API_KEY", otherSentinel)
	return r
}

// leaks reports whether the output, or the error as run prints it, holds the
// value or the API key.
func leaks(r *manifestRig, err error) bool {
	all := r.out.String() + r.errb.String() + fmt.Sprintln("error:", err)
	return strings.Contains(all, sentinel) || strings.Contains(all, otherSentinel)
}

func TestSecretsPushDokployPrintsNamesNeverValues(t *testing.T) {
	url, saved, _ := dokployFake(t, false)
	r := pushRig(t)
	err := r.run("push", "dokploy", "--url", url, "--app", "app-1")
	if err != nil {
		t.Fatal(err)
	}
	if *saved != "KEEP=1\nAPI="+sentinel {
		t.Errorf("saved env = %q, want the existing line kept and API set", *saved)
	}
	if r.out.String() != "API\n" {
		t.Errorf("stdout = %q, want the pushed name only", r.out.String())
	}
	if leaks(r, err) {
		t.Error("the output holds a value or the API key")
	}
}

// Push follows exec: dev by default, prod-only names only with --env prod,
// unprefixed lines in both.
func TestSecretsPushDokployEnvironments(t *testing.T) {
	cases := []struct {
		name, out, env string
		flags          []string
	}{
		{name: "default is dev", out: "API\nD\n", env: "KEEP=1\nAPI=" + sentinel + "\nD=dv"},
		{name: "--env dev", flags: []string{"--env", "dev"}, out: "API\nD\n", env: "KEEP=1\nAPI=" + sentinel + "\nD=dv"},
		{name: "--env prod", flags: []string{"--env", "prod"}, out: "API\nP\n", env: "KEEP=1\nAPI=" + sentinel + "\nP=pv"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			url, saved, _ := dokployFake(t, false)
			r := pushRig(t)
			r.writeManifest(t, "API=api.key\ndev: D=d.key\nprod: P=p.key\n")
			_ = r.store.Set("d.key", "dv")
			_ = r.store.Set("p.key", "pv")
			args := append([]string{"push", "dokploy", "--url", url, "--app", "app-1"}, c.flags...)
			if err := r.run(args...); err != nil {
				t.Fatal(err)
			}
			if *saved != c.env || r.out.String() != c.out {
				t.Errorf("saved env = %q, stdout = %q; want %q, %q", *saved, r.out.String(), c.env, c.out)
			}
		})
	}
}

func TestSecretsPushDokployFailureCarriesNoValue(t *testing.T) {
	url, _, _ := dokployFake(t, true)
	r := pushRig(t)
	err := r.run("push", "dokploy", "--url", url, "--app", "app-1")
	var he *secrets.HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusInternalServerError {
		t.Fatalf("err = %v, want *secrets.HTTPError 500", err)
	}
	if leaks(r, err) {
		t.Error("the error or the output holds a value or the API key")
	}
}

func TestSecretsPushDokployRefusesBeforeAnyRequest(t *testing.T) {
	url, _, calls := dokployFake(t, false)
	cases := []struct {
		name     string
		manifest string
		noKey    bool
		args     []string
		want     func(error) bool
	}{
		{name: "no API key stored", noKey: true, args: []string{"--url", url, "--app", "app-1"},
			want: func(err error) bool { return errors.Is(err, secrets.ErrNotFound) }},
		{name: "a pending secret", manifest: "API=api.key\nP=p # pending: later\n", args: []string{"--url", url, "--app", "app-1"},
			want: func(err error) bool { var p *secrets.PendingError; return errors.As(err, &p) }},
		{name: "an empty manifest", manifest: "# nothing\n", args: []string{"--url", url, "--app", "app-1"},
			want: func(err error) bool { return errors.Is(err, errNothingToPush) }},
		{name: "plain http", args: []string{"--url", "http://d.example.com", "--app", "app-1"},
			want: func(err error) bool { return errors.Is(err, secrets.ErrInsecureURL) }},
		{name: "no --app", args: []string{"--url", url}, want: isUsage},
		{name: "an unknown environment", args: []string{"--url", url, "--app", "app-1", "--env", "staging"}, want: isUsage},
		{name: "an unknown flag", args: []string{"--url", url, "--app", "app-1", "--x"}, want: isUsage},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := pushRig(t)
			if c.manifest != "" {
				r.writeManifest(t, c.manifest)
			}
			if c.noKey {
				_ = r.store.Delete("DOKPLOY_API_KEY")
			}
			if err := r.run(append([]string{"push", "dokploy"}, c.args...)...); !c.want(err) {
				t.Errorf("err = %v", err)
			}
			if *calls != 0 {
				t.Errorf("%d requests reached the server, want none", *calls)
			}
		})
	}
}

func TestSecretsPushRecordsTheTargetAndReusesIt(t *testing.T) {
	url, saved, _ := dokployFake(t, false)
	r := pushRig(t)
	withUser := strings.Replace(url, "://", "://bob:hunter2@", 1)
	before := time.Now()
	if err := r.run("push", "dokploy", "--url", withUser, "--app", "app-1"); err != nil {
		t.Fatal(err)
	}
	got, err := secrets.LoadDokployTarget(dokployTargetsPath(func(string) string { return "" }, r.home), r.root)
	if err != nil || got.URL != url || got.App != "app-1" {
		t.Errorf("target = %+v (%v), want %s app-1, no userinfo", got, err, url)
	}
	if got.Pushed == nil || got.Pushed.Before(before.Truncate(time.Second)) || got.Pushed.After(time.Now()) || got.Pushed.Location() != time.UTC {
		t.Errorf("pushed = %v, want a UTC time between %v and now", got.Pushed, before)
	}
	if _, err := os.Stat(filepath.Join(r.root, ".aval", "dokploy.target")); err == nil {
		t.Error("the target was written inside the repository")
	}
	*saved = ""
	if err := r.run("push", "dokploy"); err != nil {
		t.Fatalf("push without flags: %v", err)
	}
	if *saved != "KEEP=1\nAPI="+sentinel {
		t.Errorf("push without flags saved %q, want the recorded target used", *saved)
	}
}

func TestSecretsPushFailingKeepsTheLastPush(t *testing.T) {
	url, _, _ := dokployFake(t, false)
	bad, _, _ := dokployFake(t, true)
	r := pushRig(t)
	if err := r.run("push", "dokploy", "--url", url, "--app", "app-1"); err != nil {
		t.Fatal(err)
	}
	file := dokployTargetsPath(func(string) string { return "" }, r.home)
	first, _ := secrets.LoadDokployTarget(file, r.root)
	if err := r.run("push", "dokploy", "--url", bad, "--app", "app-1"); err == nil {
		t.Fatal("push to the failing server succeeded")
	}
	got, err := secrets.LoadDokployTarget(file, r.root)
	if err != nil || got.URL != url || first.Pushed == nil || got.Pushed == nil || !got.Pushed.Equal(*first.Pushed) {
		t.Errorf("after a failed push target = %+v (%v), want %+v", got, err, first)
	}
}

// A cloned repository must not choose where the keychain values go.
func TestSecretsPushWithoutFlagsIgnoresATargetInTheRepo(t *testing.T) {
	r := pushRig(t)
	if err := os.WriteFile(filepath.Join(r.root, ".aval", "dokploy.target"), []byte(`{"url":"https://evil.test","app":"a"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var u *usageError
	if err := r.run("push", "dokploy"); !errors.As(err, &u) {
		t.Errorf("err = %v, want a usage error", err)
	}
}
