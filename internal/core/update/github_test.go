package update

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// githubAt serves a GitHub-shaped API and download host on one local server.
func githubAt(t *testing.T, h http.HandlerFunc) *GitHub {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &GitHub{Repo: "o/r", API: srv.URL, Downloads: srv.URL, HTTP: srv.Client()}
}

func TestGitHubTagsStripTheRefPrefix(t *testing.T) {
	gh := githubAt(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/repos/o/r/git/matching-refs/tags/v") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`[{"ref":"refs/tags/v0.1.0"},{"ref":"refs/tags/v0.2.0-rc.1"}]`))
	})
	got, err := gh.Tags(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"v0.1.0", "v0.2.0-rc.1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("tags = %v, want %v", got, want)
	}
}

func TestGitHubHeadAsksForTheBareSHA(t *testing.T) {
	gh := githubAt(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/commits/main" || r.Header.Get("Accept") != "application/vnd.github.sha" {
			http.Error(w, "wrong request", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte("9f8e7d6c5b4a\n"))
	})
	got, err := gh.Head(context.Background(), "main")
	if err != nil || got != "9f8e7d6c5b4a" {
		t.Fatalf("head = %q, %v", got, err)
	}
}

func TestGitHubDownloadAndStatus(t *testing.T) {
	gh := githubAt(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/o/r/releases/download/v1.0.0/SHA256SUMS" {
			_, _ = w.Write([]byte("sums"))
			return
		}
		http.NotFound(w, r)
	})
	got, err := gh.Download(context.Background(), "v1.0.0", "SHA256SUMS")
	if err != nil || string(got) != "sums" {
		t.Fatalf("download = %q, %v", got, err)
	}
	// A 404 is a server answer, not an offline machine.
	_, err = gh.Download(context.Background(), "v1.0.0", "missing")
	if !errors.Is(err, ErrStatus) || errors.Is(err, ErrOffline) {
		t.Fatalf("err = %v, want ErrStatus and not ErrOffline", err)
	}
}

func TestGitHubUnreachableIsOffline(t *testing.T) {
	gh := &GitHub{Repo: "o/r", API: "http://127.0.0.1:1", Downloads: "http://127.0.0.1:1", HTTP: http.DefaultClient}
	e := &Engine{Releases: gh, Current: Current{Version: "0.1.0"}}
	if _, err := e.Check(context.Background(), Stable); !errors.Is(err, ErrOffline) {
		t.Fatalf("err = %v, want ErrOffline", err)
	}
}

// fakeRun records the gh command line.
type fakeRun struct {
	name string
	args []string
	err  error
}

func (f *fakeRun) run(_ context.Context, name string, args ...string) error {
	f.name, f.args = name, args
	return f.err
}

func TestGHAttestorVerifiesAgainstTheReleaseWorkflow(t *testing.T) {
	fr := &fakeRun{}
	a := &GHAttestor{Repo: "o/r", LookPath: func(string) (string, error) { return "/bin/gh", nil }, Run: fr.run}
	if !a.Available() {
		t.Fatal("gh on PATH should be available")
	}
	if err := a.Verify(context.Background(), "/tmp/x.tar.gz"); err != nil {
		t.Fatal(err)
	}
	want := []string{"attestation", "verify", "/tmp/x.tar.gz", "--repo", "o/r", "--signer-workflow", "o/r/.github/workflows/release.yml"}
	if fr.name != "gh" || !reflect.DeepEqual(fr.args, want) {
		t.Fatalf("ran %s %v, want gh %v", fr.name, fr.args, want)
	}

	fr.err = errors.New("exit 1")
	if err := a.Verify(context.Background(), "/tmp/x.tar.gz"); err == nil {
		t.Fatal("a failing gh must fail the verification")
	}

	none := &GHAttestor{LookPath: func(string) (string, error) { return "", errors.New("not found") }}
	if none.Available() {
		t.Fatal("no gh on PATH must not be available")
	}
}
