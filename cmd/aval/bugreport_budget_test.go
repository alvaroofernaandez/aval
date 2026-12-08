package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

// bugreportBudgetLimit is the archive ceiling of issue #50: 200 KB.
const bugreportBudgetLimit = 200 * 1024

// fullBugreportFixture is a scratch machine where every section of the report
// exists at its limit: a checkout with a manifest (so doctor and the managed
// files run), a guard deny record, and twice as many relay metrics as the
// archive keeps.
func fullBugreportFixture(tb testing.TB) (env map[string]string, repo string) {
	tb.Helper()
	home := tb.TempDir()
	env = withHomeVars(map[string]string{"HOME": home, "PATH": "", "USER": plantedUser})
	priv := filepath.Join(home, ".config", "aval", "private")
	if err := os.MkdirAll(priv, 0o700); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(priv, "guard.last-deny"), []byte("rule\texact\tcat x\n"), 0o600); err != nil {
		tb.Fatal(err)
	}
	repo = tb.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "home"), 0o755); err != nil {
		tb.Fatal(err)
	}
	manifest := "[git]\nlabel = Git\ndetail = d\nplatforms = all\n\nhome/gitconfig  .gitconfig\n"
	if err := os.WriteFile(filepath.Join(repo, "install.manifest"), []byte(manifest), 0o644); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "home", "gitconfig"), []byte("x"), 0o644); err != nil {
		tb.Fatal(err)
	}
	store := statefs.Store{Dir: filepath.Join(home, ".local", "state", "aval", "relay")}
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	for i := 0; i < 2*bugreportLogLines; i++ {
		m := statefs.Metric{At: at.Add(time.Duration(i) * time.Minute), Session: "s", Trigger: "threshold", Action: "replace", Source: "transcript", Before: 150000 + i, After: 20000, Floor: 10000}
		if err := store.AppendMetric(m); err != nil {
			tb.Fatal(err)
		}
	}
	return env, repo
}

func runFullBugreport(tb testing.TB, env map[string]string, repo, archive string) {
	tb.Helper()
	var out, errb bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, env: envMap(env), prober: presentProber("git")}
	if err := dispatch([]string{"--repo", repo, "bugreport", "--out", archive}, c); err != nil {
		tb.Fatal(err)
	}
}

// TestBugreportOpensNoNetworkConnection is AC-7 of issue #50: neither the HTTP
// client nor the resolver may be reached while the archive is built.
func TestBugreportOpensNoNetworkConnection(t *testing.T) {
	env, repo := fullBugreportFixture(t)
	oldT, oldR := http.DefaultTransport, net.DefaultResolver
	t.Cleanup(func() { http.DefaultTransport, net.DefaultResolver = oldT, oldR })
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Errorf("bugreport made an HTTP request to %s", r.URL.Host)
		return nil, errors.New("no network")
	})
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(_ context.Context, network, addr string) (net.Conn, error) {
		t.Errorf("bugreport dialed %s %s", network, addr)
		return nil, errors.New("no network")
	}}
	archive := filepath.Join(t.TempDir(), "out.tar.gz")
	runFullBugreport(t, env, repo, archive)
	files := readArchive(t, archive)
	for _, want := range []string{"doctor.json", "deps.json", "logs/relay-metrics.jsonl"} {
		if _, ok := files[want]; !ok {
			t.Errorf("member %q missing; have %v", want, keys(files))
		}
	}
}

// TestBugreportArchiveStaysUnderTheSizeBudget is the size half of the budget of
// issue #50: under 200 KB with the defaults and every log at its limit.
func TestBugreportArchiveStaysUnderTheSizeBudget(t *testing.T) {
	env, repo := fullBugreportFixture(t)
	archive := filepath.Join(t.TempDir(), "out.tar.gz")
	runFullBugreport(t, env, repo, archive)
	info, err := os.Stat(archive)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() >= bugreportBudgetLimit {
		t.Errorf("archive is %d bytes, budget %d", info.Size(), bugreportBudgetLimit)
	}
	if n := strings.Count(readArchive(t, archive)["logs/relay-metrics.jsonl"], "\n"); n != bugreportLogLines {
		t.Errorf("relay metrics lines = %d, want the last %d", n, bugreportLogLines)
	}
}

// BenchmarkBugreport is the time half of the budget (under 3 s): the whole
// command over the full fixture, with the archive size reported next to it.
// Run: go test ./cmd/aval -run '^$' -bench Bugreport -benchmem
func BenchmarkBugreport(b *testing.B) {
	env, repo := fullBugreportFixture(b)
	archive := filepath.Join(b.TempDir(), "out.tar.gz")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		runFullBugreport(b, env, repo, archive)
	}
	b.StopTimer()
	if info, err := os.Stat(archive); err == nil {
		b.ReportMetric(float64(info.Size()), "archive-bytes")
	}
}
