package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/budget"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// slowGuard answers 50 ms for the guard and 1 ms for everything else.
func slowGuard(string) budget.Measure {
	return func(t budget.Target) (time.Duration, error) {
		if t.Name == "hook guard" {
			return 50 * time.Millisecond, nil
		}
		return time.Millisecond, nil
	}
}

func benchIO(out *bytes.Buffer) cmdIO {
	return cmdIO{stdin: strings.NewReader(""), stdout: out, stderr: &bytes.Buffer{}, env: envMap(map[string]string{"AVAL_LANG": "en"})}
}

func TestBenchOverBudgetExitsOne(t *testing.T) {
	var out bytes.Buffer
	err := runBenchWith([]string{"--runs", "3"}, uiFlags{}, benchIO(&out), slowGuard)
	if !errors.Is(err, errChecksFailed) {
		t.Fatalf("err = %v, want errChecksFailed: the guard's p95 is 50 ms over a 10 ms budget", err)
	}
	for _, want := range []string{"P50", "P95", "BUDGET", "hook guard", "OVER"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("table lacks %q:\n%s", want, out.String())
		}
	}
}

func TestBenchWithinBudgetExitsZeroAndJSON(t *testing.T) {
	var out bytes.Buffer
	fast := func(string) budget.Measure {
		return func(budget.Target) (time.Duration, error) { return time.Millisecond, nil }
	}
	if err := runBenchWith([]string{"--runs", "2", "--json", "--only", "hooks"}, uiFlags{}, benchIO(&out), fast); err != nil {
		t.Fatal(err)
	}
	var rep budget.BenchReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	if rep.Over || len(rep.Rows) == 0 {
		t.Errorf("report = %+v, want hook rows and not over", rep)
	}
	for _, r := range rep.Rows {
		if r.Group != "hooks" {
			t.Errorf("row %q in group %q despite --only hooks", r.Name, r.Group)
		}
	}
}

func TestBenchUnknownGroupIsAUsageError(t *testing.T) {
	var out bytes.Buffer
	err := runBenchWith([]string{"--only", "nope"}, uiFlags{}, benchIO(&out), slowGuard)
	var u *usageError
	if !errors.As(err, &u) || !errors.Is(err, budget.ErrUnknownGroup) {
		t.Fatalf("err = %v, want a usage error wrapping ErrUnknownGroup", err)
	}
}

func TestBenchOnlyNewGroupsAreMeasuredAndSkipsAreShown(t *testing.T) {
	fast := func(string) budget.Measure {
		return func(budget.Target) (time.Duration, error) { return time.Millisecond, nil }
	}
	for _, group := range []string{"doctor", "sync"} {
		var out bytes.Buffer
		if err := runBenchWith([]string{"--runs", "2", "--json", "--only", group}, uiFlags{}, benchIO(&out), fast); err != nil {
			t.Fatalf("--only %s: %v", group, err)
		}
		var rep budget.BenchReport
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil || len(rep.Rows) != 1 || rep.Rows[0].Group != group {
			t.Errorf("--only %s: rows = %+v (err %v), want exactly that group", group, rep.Rows, err)
		}
	}
	var out bytes.Buffer
	rep := &budget.BenchReport{Rows: []budget.BenchRow{{Group: "zsh", Name: "zsh startup", BudgetMs: 80, Skipped: true}}}
	if err := renderBench(&out, rep, i18n.New("en")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "skipped") || strings.Contains(out.String(), "OVER") {
		t.Errorf("table = %q, want a skipped row", out.String())
	}
}
