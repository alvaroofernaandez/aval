package budget

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// scripted returns the durations in order, one per call, whatever the target.
func scripted(ms ...int) Measure {
	i := 0
	return func(Target) (time.Duration, error) {
		d := time.Duration(ms[i]) * time.Millisecond
		i++
		return d, nil
	}
}

func TestBenchP95OverBudgetIsOver(t *testing.T) {
	tg := Target{Group: "hooks", Name: "guard", Budget: 20 * time.Millisecond}
	// The first value is the warm-up and must be discarded.
	rep, err := Bench(BenchOptions{Runs: 3, Targets: []Target{tg}, Measure: scripted(900, 5, 6, 50)})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rep.Rows))
	}
	r := rep.Rows[0]
	if r.P50Ms != 6 || r.P95Ms != 50 || r.MaxMs != 50 || r.BudgetMs != 20 {
		t.Errorf("row = %+v, want p50 6, p95 50, max 50, budget 20", r)
	}
	if !r.Over || !rep.Over {
		t.Errorf("Over = %v/%v, want true: p95 50 ms > budget 20 ms", r.Over, rep.Over)
	}
}

func TestBenchUnderBudgetIsNotOver(t *testing.T) {
	tg := Target{Group: "hooks", Name: "guard", Budget: 20 * time.Millisecond}
	rep, err := Bench(BenchOptions{Runs: 3, Targets: []Target{tg}, Measure: scripted(900, 5, 6, 7)})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Rows) != 1 || rep.Over || rep.Rows[0].Over || rep.Rows[0].P95Ms != 7 {
		t.Errorf("report = %+v, want one row, p95 7, not over", rep)
	}
}

func TestBenchTargetsReuseTheHookBudgets(t *testing.T) {
	got := map[string]Target{}
	for _, tg := range BenchTargets(t.TempDir(), 20*time.Millisecond) {
		got[tg.Name] = tg
	}
	if g := got["hook guard"].Budget; g != guardBudget {
		t.Errorf("guard budget = %s, want guardBudget %s", g, guardBudget)
	}
	for _, name := range []string{"hook fmt", "hook done-gate", "hook plan-gate", "hook lessons", "hook rate-guard", "statusline"} {
		tg, ok := got[name]
		if !ok {
			t.Errorf("target %q missing from the registry", name)
		} else if tg.Budget != 20*time.Millisecond {
			t.Errorf("%s budget = %s, want 20ms", name, tg.Budget)
		}
	}
}

func TestIsolatedEnvReplacesUserState(t *testing.T) {
	base := []string{"PATH=/bin", "HOME=/real", "XDG_CONFIG_HOME=/real/.config", "USERPROFILE=C:\\real"}
	env := isolatedEnv(base, "/tmp/bench")
	want := map[string]bool{"PATH=/bin": true, "HOME=/tmp/bench": true, "USERPROFILE=/tmp/bench": true}
	if len(env) != len(want) {
		t.Fatalf("env = %v, want %d entries", env, len(want))
	}
	for _, kv := range env {
		if !want[kv] {
			t.Errorf("unexpected %q in %v", kv, env)
		}
	}
}

func TestBenchJSONHasAggregatesOnly(t *testing.T) {
	rep := &BenchReport{Rows: []BenchRow{{Group: "hooks", Name: "hook guard", Runs: 3, P50Ms: 6, P95Ms: 50, MaxMs: 50, BudgetMs: 10, Over: true}}, Over: true}
	var b strings.Builder
	if err := RenderBenchJSON(&b, rep); err != nil {
		t.Fatal(err)
	}
	want := `{"rows":[{"group":"hooks","name":"hook guard","runs":3,"p50_ms":6,"p95_ms":50,"max_ms":50,"budget_ms":10,"over":true}],"over_budget":true}`
	got := strings.NewReplacer("\n", "", "  ", "", ": ", ":").Replace(b.String())
	if got != want {
		t.Errorf("json = %s\nwant   %s", got, want)
	}
}

func TestBenchOnly(t *testing.T) {
	ts := []Target{
		{Group: "hooks", Name: "guard", Budget: time.Second},
		{Group: "statusline", Name: "statusline", Budget: time.Second},
	}
	zero := func(Target) (time.Duration, error) { return 0, nil }

	rep, err := Bench(BenchOptions{Runs: 1, Only: "statusline", Targets: ts, Measure: zero})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Rows) != 1 || rep.Rows[0].Name != "statusline" {
		t.Errorf("rows = %+v, want only the statusline", rep.Rows)
	}

	_, err = Bench(BenchOptions{Runs: 1, Only: "nope", Targets: ts, Measure: zero})
	if !errors.Is(err, ErrUnknownGroup) {
		t.Errorf("err = %v, want ErrUnknownGroup", err)
	}
}
