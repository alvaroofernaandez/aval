package tests

import (
	"testing"
	"time"
)

// The budgets of the aval core model (#12): restoring 50 terminals from the
// snapshot and journal, and one layout operation on a 50-pane model, gated on
// the Go benchmarks that measure them. Like the other budget tests, the gate is
// the fastest run (see secrets_budget_test.go).
func TestCoreModelBudgets(t *testing.T) {
	needTool(t, "go")
	slow(t)
	got := fastestNs(t, "./internal/core/model", "^Benchmark(Restore50Terminals|Layout)")
	for _, c := range []struct {
		bench  string
		budget time.Duration
	}{
		{"BenchmarkRestore50Terminals", 500 * time.Millisecond},
		{"BenchmarkLayoutSplit", time.Millisecond},
		{"BenchmarkLayoutClose", time.Millisecond},
		{"BenchmarkLayoutMove", time.Millisecond},
		{"BenchmarkLayoutResize", time.Millisecond},
	} {
		ns, ok := got[c.bench]
		if !ok {
			t.Errorf("./internal/core/model printed no result for %s", c.bench)
			continue
		}
		d := time.Duration(ns)
		t.Logf("%s: fastest %v, budget %v", c.bench, d, c.budget)
		isTrue(t, c.bench+" fastest run "+d.String()+" is under "+c.budget.String(), d < c.budget)
	}
}
