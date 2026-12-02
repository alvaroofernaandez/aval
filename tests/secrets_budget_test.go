package tests

import (
	"regexp"
	"strconv"
	"testing"
	"time"
)

// The latency budgets of the secrets feature (#138), gated on the Go
// benchmarks that measure them with the in-memory store. The real keychain adds
// its own latency, which docs/guides/secrets.md reports.
//
// Like the other budget tests, the gate is the fastest run: load from other
// processes only adds time, a regression slows every run (#125).

var benchLineRe = regexp.MustCompile(`(?m)^(Benchmark\w+?)(?:-\d+)?\s+\d+\s+([\d.]+) ns/op`)

// fastestNs runs the benchmarks matching pattern in pkg and returns the lowest
// ns/op seen for each.
func fastestNs(t *testing.T, pkg, pattern string) map[string]float64 {
	t.Helper()
	r := run(repo, nil, "", "go", "test", "-run", "^$", "-bench", pattern, "-benchtime", "10x", "-count", "5", pkg)
	if r.Code != 0 {
		t.Fatalf("go test -bench %s %s failed:\n%s", pattern, pkg, r.Out())
	}
	best := map[string]float64{}
	for _, m := range benchLineRe.FindAllStringSubmatch(r.Stdout, -1) {
		ns, _ := strconv.ParseFloat(m[2], 64)
		if cur, ok := best[m[1]]; !ok || ns < cur {
			best[m[1]] = ns
		}
	}
	return best
}

func TestSecretsBudgets(t *testing.T) {
	needTool(t, "go")
	slow(t)
	for _, c := range []struct {
		pkg, bench string
		budget     time.Duration
	}{
		{"./cmd/aval", "BenchmarkSecretsGet", 50 * time.Millisecond},
		{"./cmd/aval", "BenchmarkSecretsExec", 50 * time.Millisecond},
		{"./internal/core/doctor", "BenchmarkMigrateSecrets10Servers", time.Second},
	} {
		got, ok := fastestNs(t, c.pkg, "^"+c.bench+"$")[c.bench]
		if !ok {
			t.Errorf("%s printed no result for %s", c.pkg, c.bench)
			continue
		}
		d := time.Duration(got)
		t.Logf("%s: fastest %v, budget %v", c.bench, d, c.budget)
		isTrue(t, c.bench+" fastest run "+d.String()+" is under "+c.budget.String(), d < c.budget)
	}
}
