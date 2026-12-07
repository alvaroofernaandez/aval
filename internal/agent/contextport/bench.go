package contextport

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Corpus is the fixed set of commands `aval bench context` runs, in the
// repository SeedRepo writes. They are what an agent runs most.
var Corpus = []string{
	"ls -la",
	"git status",
	"git log -n 30",
	"git diff HEAD~3",
	"find . -name '*.go' -not -path './.git/*'",
	"grep -rn func . --include=*.go",
	"cat main.go",
}

// Row is one corpus command measured with the filter and without it.
type Row struct {
	Command       string  `json:"command"`
	RawBytes      int     `json:"raw_bytes"`
	FilteredBytes int     `json:"filtered_bytes"`
	RawMs         float64 `json:"raw_ms"`      // median
	FilteredMs    float64 `json:"filtered_ms"` // median
}

// SavedPct is the share of the raw bytes the filter removed.
func (r Row) SavedPct() float64 {
	if r.RawBytes == 0 {
		return 0
	}
	return 100 * float64(r.RawBytes-r.FilteredBytes) / float64(r.RawBytes)
}

// Report is the result of Bench.
type Report struct {
	Filter string `json:"filter"`
	Rows   []Row  `json:"rows"`
}

// Bench runs every command raw and through f, in dir: one warm-up run (which
// gives the byte counts), then runs timed runs of each, reporting the median.
func Bench(ctx context.Context, f OutputFilter, run Runner, dir string, commands []string, runs int) (*Report, error) {
	rep := &Report{Filter: f.Name()}
	raw := Passthrough{Run: run}
	for _, c := range commands {
		row := Row{Command: c}
		var rawTimes, filtTimes []time.Duration
		for i := range runs + 1 { // run 0 is the warm-up and gives the byte counts
			t0 := time.Now()
			r, err := raw.Filter(ctx, dir, c)
			if err != nil {
				return nil, err
			}
			t1 := time.Now()
			g, err := f.Filter(ctx, dir, c)
			if err != nil {
				return nil, err
			}
			if i == 0 {
				row.RawBytes, row.FilteredBytes = len(r), len(g)
				continue
			}
			rawTimes, filtTimes = append(rawTimes, t1.Sub(t0)), append(filtTimes, time.Since(t1))
		}
		row.RawMs, row.FilteredMs = medianMs(rawTimes), medianMs(filtTimes)
		rep.Rows = append(rep.Rows, row)
	}
	return rep, nil
}

func medianMs(d []time.Duration) float64 {
	slices.Sort(d)
	return float64(d[len(d)/2]) / float64(time.Millisecond)
}

// SeedRepo writes the repository the corpus runs in: Go files and a short git
// history. It needs git on PATH.
func SeedRepo(ctx context.Context, run Runner, dir string) error {
	for p := range 8 {
		pkg := filepath.Join(dir, fmt.Sprintf("pkg%d", p))
		if err := os.MkdirAll(pkg, 0o755); err != nil {
			return err
		}
		for f := range 4 {
			if err := writeGo(filepath.Join(pkg, fmt.Sprintf("f%d.go", f)), fmt.Sprintf("pkg%d", p), 0); err != nil {
				return err
			}
		}
	}
	if err := writeGo(filepath.Join(dir, "main.go"), "main", 0); err != nil {
		return err
	}
	git := func(args ...string) error {
		args = append([]string{"-c", "user.email=bench@aval", "-c", "user.name=bench", "-c", "commit.gpgsign=false"}, args...)
		if _, code, err := run(ctx, dir, "git", args...); err != nil || code != 0 {
			return fmt.Errorf("git %s: exit %d, %v", args[6], code, err)
		}
		return nil
	}
	if err := git("init", "-q"); err != nil {
		return err
	}
	if err := git("add", "."); err != nil {
		return err
	}
	if err := git("commit", "-q", "-m", "seed"); err != nil {
		return err
	}
	for c := 1; c <= 4; c++ { // history for log and diff
		for p := range 8 {
			if err := writeGo(filepath.Join(dir, fmt.Sprintf("pkg%d", p), "f0.go"), fmt.Sprintf("pkg%d", p), c); err != nil {
				return err
			}
		}
		if err := git("commit", "-q", "-am", fmt.Sprintf("change %d", c)); err != nil {
			return err
		}
	}
	// A dirty tree for `git status`.
	return writeGo(filepath.Join(dir, "main.go"), "main", 9)
}

func writeGo(path, pkg string, rev int) error {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	for i := range 12 {
		fmt.Fprintf(&b, "// Func%d is revision %d of a function that exists to give the bench something to print.\nfunc Func%d() int { return %d }\n\n", i, rev, i, i+rev)
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}
