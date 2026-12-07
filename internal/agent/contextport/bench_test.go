package contextport

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

// halving is an OutputFilter that keeps the first half of what a command prints.
type halving struct{ Passthrough }

func (halving) Name() string    { return "halving" }
func (halving) Available() bool { return true }
func (h halving) Filter(ctx context.Context, dir, command string) ([]byte, error) {
	out, err := h.Passthrough.Filter(ctx, dir, command)
	return out[:len(out)/2], err
}

func TestBenchCountsBytesAndTimesBothPaths(t *testing.T) {
	run := ExecRunner()
	rep, err := Bench(context.Background(), halving{Passthrough{Run: run}}, run, t.TempDir(), []string{"printf 12345678", "printf ab"}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Filter != "halving" || len(rep.Rows) != 2 {
		t.Fatalf("Report = %+v", rep)
	}
	r := rep.Rows[0]
	if r.Command != "printf 12345678" || r.RawBytes != 8 || r.FilteredBytes != 4 || r.SavedPct() != 50 {
		t.Errorf("row = %+v, saved %v; want 8 raw, 4 filtered, 50%%", r, r.SavedPct())
	}
	if r.RawMs <= 0 || r.FilteredMs <= 0 {
		t.Errorf("row = %+v, want both latencies measured", r)
	}
}

func TestBenchWithPassthroughSavesNothing(t *testing.T) {
	run := ExecRunner()
	rep, err := Bench(context.Background(), Passthrough{Run: run}, run, t.TempDir(), []string{"printf abc"}, 1)
	if err != nil || rep.Rows[0].SavedPct() != 0 || rep.Filter != "passthrough" {
		t.Fatalf("Report = %+v, %v; want a 0%% saving", rep, err)
	}
}

func TestBenchStopsOnAnUnstartableShell(t *testing.T) {
	run := ExecRunner()
	if _, err := Bench(context.Background(), Passthrough{Run: run}, run, t.TempDir()+"/missing", []string{"true"}, 1); !errors.Is(err, ErrRun) {
		t.Fatalf("error = %v, want ErrRun", err)
	}
}

func TestSeedRepoMakesTheCorpusRunnable(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil || runtime.GOOS == "windows" {
		t.Skip("git or sh is not available")
	}
	run := ExecRunner("HOME=" + t.TempDir())
	dir := t.TempDir()
	if err := SeedRepo(context.Background(), run, dir); err != nil {
		t.Fatal(err)
	}
	for _, c := range Corpus {
		out, err := Passthrough{Run: run}.Filter(context.Background(), dir, c)
		if err != nil || len(strings.TrimSpace(string(out))) == 0 {
			t.Errorf("%q printed %q, %v; want output in the seeded repository", c, out, err)
		}
	}
}
