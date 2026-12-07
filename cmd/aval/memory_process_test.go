package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/memory"
)

// BenchmarkMemoryProcess10k is the hook budget: the wall time of a whole
// `aval memory` process, from exec to exit, over 10,000 observations in a
// throwaway state dir. It needs a built binary:
//
//	go build -o /tmp/aval ./cmd/aval && AVAL_BIN=/tmp/aval go test ./cmd/aval -run '^$' -bench MemoryProcess10k -benchtime 100x
func BenchmarkMemoryProcess10k(b *testing.B) {
	bin := os.Getenv("AVAL_BIN")
	if bin == "" {
		b.Skip("AVAL_BIN is not set")
	}
	state := b.TempDir()
	env := append(os.Environ(), "XDG_STATE_HOME="+state, "HOME="+state)
	var obs []memory.Observation
	for i := range 10000 {
		obs = append(obs, memory.Observation{
			Project: "bench", Type: "decision", Title: fmt.Sprintf("Decision %d about topic%d", i, i%50),
			Content: fmt.Sprintf("We chose option %d because of reason%d and constraint %d", i, i%97, i%13),
		})
	}
	file := filepath.Join(b.TempDir(), "seed.jsonl")
	f, err := os.Create(file)
	if err != nil {
		b.Fatal(err)
	}
	if err := memory.WriteJSONL(f, obs); err != nil {
		b.Fatal(err)
	}
	f.Close()
	run := func(args ...string) time.Duration {
		cmd := exec.Command(bin, append([]string{"memory"}, args...)...)
		cmd.Env = env
		start := time.Now()
		if out, err := cmd.CombinedOutput(); err != nil {
			b.Fatalf("aval memory %v: %v\n%s", args, err, out)
		}
		return time.Since(start)
	}
	run("import", file)
	for name, args := range map[string][]string{
		"search":  {"search", "reason42", "constraint", "--project", "bench", "--limit", "10"},
		"context": {"context", "--project", "bench"},
	} {
		b.Run(name, func(b *testing.B) {
			var times []time.Duration
			for range b.N {
				times = append(times, run(args...))
			}
			slices.Sort(times)
			ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
			b.ReportMetric(ms(times[len(times)/2]), "p50-ms")
			b.ReportMetric(ms(times[len(times)*95/100]), "p95-ms")
		})
	}
}
