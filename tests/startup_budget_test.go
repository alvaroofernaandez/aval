package tests

import (
	"testing"
	"time"
)

// BenchmarkStartup is the wall time of one process start of the real binary
// on a command that opens no PTY: `aval version`.
func BenchmarkStartup(b *testing.B) {
	bin := avalBin(b)
	for i := 0; i < b.N; i++ {
		if r := run(repo, nil, "", bin, "version"); r.Code != 0 {
			b.Fatalf("aval version exited %d:\n%s", r.Code, r.Out())
		}
	}
}

// The startup budget of the Windows issue (#34): a command that opens no PTY
// starts in under 100 ms. The gate is the fastest run, like the other budgets
// (see secrets_budget_test.go), and it runs on every OS in CI: windows-latest
// is the only proof for the Windows number.
func TestStartupBudget(t *testing.T) {
	needTool(t, "go")
	slow(t)
	const budget = 100 * time.Millisecond
	got := fastestNs(t, "./tests", "^BenchmarkStartup$")
	ns, ok := got["BenchmarkStartup"]
	if !ok {
		t.Fatal("./tests printed no result for BenchmarkStartup")
	}
	d := time.Duration(ns)
	t.Logf("BenchmarkStartup: fastest %v, budget %v", d, budget)
	isTrue(t, "startup fastest run "+d.String()+" is under "+budget.String(), d < budget)
}
