package budget

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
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

// The secrets wrap (ADR 0013) shares the guard's 10 ms budget; its target runs
// in a seeded repository whose manifest declares the payload's command.
func TestBenchTargetsMeasureTheDeclaredRewrite(t *testing.T) {
	home := t.TempDir()
	if err := SeedBenchRepo(home); err != nil {
		t.Fatal(err)
	}
	got := map[string]Target{}
	for _, tg := range BenchTargets(home, 20*time.Millisecond) {
		got[tg.Name] = tg
	}
	if _, ok := got["hook rtk-rewrite"]; ok {
		t.Error("rtk-rewrite is not installed, so the bench must not measure it")
	}
	if g := got["hook secrets-wrap"].Budget; g != guardBudget {
		t.Errorf("secrets-wrap budget = %s, want %s", g, guardBudget)
	}
	d, ok := got["hook secrets-wrap (declared)"]
	if !ok || d.Budget != guardBudget {
		t.Fatalf("declared target = %+v, want budget %s", d, guardBudget)
	}
	var p struct {
		Cwd       string `json:"cwd"`
		ToolInput struct {
			Command string `json:"command"`
		} `json:"tool_input"`
	}
	if err := json.Unmarshal(d.Stdin, &p); err != nil {
		t.Fatal(err)
	}
	man, err := os.ReadFile(filepath.Join(filepath.Dir(p.Cwd), ".aval", "secrets.manifest"))
	if err != nil || !strings.Contains(string(man), "run "+p.ToolInput.Command+"\n") {
		t.Errorf("manifest %q (err %v) must declare %q", man, err, p.ToolInput.Command)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(p.Cwd), ".git")); err != nil {
		t.Errorf("the bench repo needs .git: %v", err)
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

// The CLI commands share the offline budget (v0.3.0: under 1 s) and run against
// the seeded bench repository, never the real one.
func TestBenchTargetsCoverZshDoctorAndSync(t *testing.T) {
	home := t.TempDir()
	root := filepath.Dir(benchRepo(home))
	byGroup := map[string]Target{}
	for _, tg := range BenchTargets(home, 20*time.Millisecond) {
		byGroup[tg.Group] = tg
	}
	for group, args := range map[string][]string{
		"doctor": {"--repo", root, "doctor"},
		"sync":   {"--repo", root, "sync", "--dry-run"},
	} {
		tg, ok := byGroup[group]
		if !ok {
			t.Errorf("group %q missing from the registry", group)
			continue
		}
		if tg.Budget != cliBudget || !slices.Equal(tg.Args, args) {
			t.Errorf("%s target = budget %s args %v, want %s %v", group, tg.Budget, tg.Args, cliBudget, args)
		}
	}
	z, ok := byGroup["zsh"]
	if !ok || z.Budget != zshBudget {
		t.Fatalf("zsh target = %+v, want budget %s", z, zshBudget)
	}
	if z.Skip == "" && (z.Exe == "" || !slices.Equal(z.Args, []string{"-i", "-c", "exit"})) {
		t.Errorf("zsh target = %+v, want `zsh -i -c exit` or a skip reason", z)
	}
	if err := SeedBenchRepo(home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "install.manifest")); err != nil {
		t.Errorf("doctor and sync need the seeded repo to be an aval repository: %v", err)
	}
}

func TestBenchSkippedTargetIsReportedNotMeasured(t *testing.T) {
	tg := Target{Group: "zsh", Name: "zsh startup", Skip: "zsh not found", Budget: time.Millisecond}
	boom := func(Target) (time.Duration, error) { return 0, errors.New("measured a skipped target") }
	rep, err := Bench(BenchOptions{Runs: 2, Only: "zsh", Targets: []Target{tg}, Measure: boom})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Rows) != 1 || !rep.Rows[0].Skipped || rep.Rows[0].Over || rep.Over {
		t.Errorf("report = %+v, want one skipped row, not over", rep)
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
