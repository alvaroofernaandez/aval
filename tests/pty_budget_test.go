package tests

import (
	"testing"
	"time"
)

// The PTY creation budget of the Windows issue (#34): creating a PTY and
// starting a program on it takes under 50 ms, on the Unix PTY and on the
// Windows ConPTY alike. Like the other budget tests, the gate is the fastest
// run (see secrets_budget_test.go). windows-latest is the only proof for the
// ConPTY number.
func TestPtyStartBudget(t *testing.T) {
	needTool(t, "go")
	slow(t)
	const budget = 50 * time.Millisecond
	got := fastestNs(t, "./internal/term/pty", "^BenchmarkPtyStart$")
	ns, ok := got["BenchmarkPtyStart"]
	if !ok {
		t.Fatal("./internal/term/pty printed no result for BenchmarkPtyStart")
	}
	d := time.Duration(ns)
	t.Logf("BenchmarkPtyStart: fastest %v, budget %v", d, budget)
	isTrue(t, "PTY creation fastest run "+d.String()+" is under "+budget.String(), d < budget)
}
