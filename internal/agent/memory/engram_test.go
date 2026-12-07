package memory

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func fakeStore(t *testing.T) (*Engram, *fakeEngram) {
	t.Helper()
	f := &fakeEngram{}
	return &Engram{run: f.runner(), dataDir: t.TempDir()}, f
}

// The contract against the simulated binary: runs everywhere, in CI too.
func TestEngramContractFake(t *testing.T) {
	RunStoreContract(t, func(t *testing.T) Store { e, _ := fakeStore(t); return e })
}

// The same contract against the real binary, on a throwaway store selected by
// ENGRAM_DATA_DIR. Skipped, never failed, when engram is not installed.
func TestEngramContractLive(t *testing.T) {
	if _, err := exec.LookPath("engram"); err != nil {
		t.Skip("engram is not installed")
	}
	RunStoreContract(t, func(t *testing.T) Store { return NewEngram(t.TempDir()) })
}

func TestEngramNeverRunsWithoutItsDataDir(t *testing.T) {
	e, f := fakeStore(t)
	ctx := context.Background()
	if _, err := e.Save(ctx, Observation{Project: "p", Title: "t", Content: "c"}); err != nil {
		t.Fatal(err)
	}
	e.Search(ctx, Query{Text: "c"})
	e.Context(ctx, "p")
	e.Export(ctx, "p")
	if len(f.calls) < 4 {
		t.Fatalf("only %d calls recorded", len(f.calls))
	}
	for i, env := range f.envs {
		if !strings.Contains(strings.Join(env, "\n"), "ENGRAM_DATA_DIR="+e.dataDir) {
			t.Errorf("call %v ran with env %v, want ENGRAM_DATA_DIR=%s", f.calls[i], env, e.dataDir)
		}
	}
}

func TestEngramMissingBinaryIsUnavailable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := NewEngram(t.TempDir()).Save(context.Background(), Observation{Title: "t", Content: "c"})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}
}

func TestEngramFailureIsErrBackend(t *testing.T) {
	failing := func(context.Context, []string, ...string) ([]byte, error) { return nil, errors.New("boom") }
	_, err := (&Engram{run: failing}).Search(context.Background(), Query{Text: "x"})
	if !errors.Is(err, ErrBackend) {
		t.Fatalf("error = %v, want ErrBackend", err)
	}
}

// Output captured from engram v3.7.2: multi-line, cut content; empty search.
func TestParseSearchRealFormat(t *testing.T) {
	out := "Found 2 memories:\n\n" +
		"[1] #4 (bug) — Multi\n    line one\nline two xxxx...\n    2026-12-07 14:12:30 | project: p9 | scope: project\n\n" +
		"[2] #3 (manual) — T2\n    m2\n    2026-12-07 14:09:38 | project: p1 | scope: personal\n\n"
	got := parseSearch([]byte(out))
	want := []Observation{
		{ID: "4", Type: "bug", Title: "Multi", Content: "line one\nline two xxxx...", Project: "p9", Scope: "project"},
		{ID: "3", Type: "manual", Title: "T2", Content: "m2", Project: "p1", Scope: "personal"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("parseSearch = %+v, want %+v", got, want)
	}
	if got := parseSearch([]byte("No memories found for: \"zebra\"\n")); len(got) != 0 {
		t.Fatalf("no-match output parsed as %+v", got)
	}
}
