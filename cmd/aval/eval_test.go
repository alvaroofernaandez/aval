package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/eval"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

func runEvalCmd(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	env := envMap(withHomeVars(map[string]string{"HOME": t.TempDir(), "PATH": ""}))
	err := dispatch(append([]string{"eval"}, args...), cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, env: env})
	return out.String(), err
}

// allowEverything is a harness whose hooks never react.
type allowEverything struct{}

func (allowEverything) Run(eval.Invocation) eval.Output { return eval.Output{} }

func TestEvalCommandPassesTheDefaultSuite(t *testing.T) {
	out, err := runEvalCmd(t, "--json")
	if err != nil {
		t.Fatalf("err = %v, want the suite to pass", err)
	}
	var rep eval.Report
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("stdout %q is not the report JSON: %v", out, err)
	}
	if rep.Failed != 0 || rep.Passed != len(eval.Default()) {
		t.Fatalf("report = %+v, want every default scenario passed", rep)
	}
}

// A harness that stops enforcing a rule fails the command with errChecksFailed.
func TestEvalCommandFailsWhenAScenarioDiffers(t *testing.T) {
	var out bytes.Buffer
	err := runEvalWith(nil, cmdIO{stdout: &out, env: func(string) string { return "" }}, allowEverything{}, i18n.New(i18n.English))
	if !errors.Is(err, errChecksFailed) {
		t.Fatalf("err = %v, want errChecksFailed", err)
	}
}

// Each suite passes against the real hooks and fails against a harness whose
// hooks never react: the scenarios discriminate.
func TestEvalSuitesCatchTheirRule(t *testing.T) {
	for _, suite := range []string{"guard", "stop", "profile", "plan-gate"} {
		t.Run(suite, func(t *testing.T) {
			sc, err := eval.Select(eval.Default(), suite)
			if err != nil {
				t.Fatalf("suite %q: %v", suite, err)
			}
			if rep := eval.Run(sc, hookRunner{}); rep.Failed != 0 || rep.Skipped != 0 || rep.Passed != len(sc) {
				t.Fatalf("real hooks: %+v, want all %d passed", rep, len(sc))
			}
			if rep := eval.Run(sc, allowEverything{}); rep.Failed == 0 {
				t.Fatalf("a harness that never reacts passed the %s suite: %+v", suite, rep)
			}
		})
	}
}

func TestEvalSuiteFlagRunsOneSuite(t *testing.T) {
	out, err := runEvalCmd(t, "--suite", "guard", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var rep eval.Report
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	guards, _ := eval.Select(eval.Default(), "guard")
	if rep.Passed != len(guards) || len(rep.Scenarios) != len(guards) {
		t.Fatalf("report = %+v, want only the %d guard scenarios", rep, len(guards))
	}
	if _, err := runEvalCmd(t, "--suite", "nope"); !errors.Is(err, eval.ErrNoSuite) {
		t.Fatalf("err = %v, want ErrNoSuite", err)
	}
}

// The JSON report of a regression: expected against actual for each failing step.
func TestEvalJSONReportGolden(t *testing.T) {
	var out bytes.Buffer
	err := runEvalWith([]string{"--suite", "guard", "--json"}, cmdIO{stdout: &out}, allowEverything{}, i18n.New(i18n.English))
	if !errors.Is(err, errChecksFailed) {
		t.Fatalf("err = %v, want errChecksFailed", err)
	}
	const golden = "testdata/eval_report.golden.json"
	if *updateGolden {
		if err := os.WriteFile(golden, out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if out.String() != string(want) {
		t.Fatalf("report changed (run with -update to review):\n%s", out.String())
	}
}

// Twenty runs give one report. The scenarios that start `go test` run once more
// at the end instead of twenty times: they only add seconds, not variation.
func TestEvalTwentyRunsGiveTheSameReport(t *testing.T) {
	var fast []eval.Scenario
	for _, sc := range eval.Default() {
		if len(sc.Needs) == 0 {
			fast = append(fast, sc)
		}
	}
	first, _ := json.Marshal(eval.Run(fast, hookRunner{}))
	for i := 1; i < 20; i++ {
		if again, _ := json.Marshal(eval.Run(fast, hookRunner{})); string(again) != string(first) {
			t.Fatalf("run %d differs:\n%s\n%s", i+1, again, first)
		}
	}
	all, _ := json.Marshal(eval.Run(eval.Default(), hookRunner{}))
	if string(all) != string(mustRun(t, eval.Default())) {
		t.Fatal("the full suite is not stable across two runs")
	}
}

func mustRun(t *testing.T, sc []eval.Scenario) []byte {
	t.Helper()
	b, err := json.Marshal(eval.Run(sc, hookRunner{}))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// forbidden fails every HTTP request and counts them.
type forbidden struct{ calls int }

func (f *forbidden) RoundTrip(*http.Request) (*http.Response, error) {
	f.calls++
	return nil, errors.New("network is forbidden in aval eval")
}

func TestEvalUsesNoNetwork(t *testing.T) {
	f := &forbidden{}
	oldT, oldC := http.DefaultTransport, http.DefaultClient.Transport
	http.DefaultTransport, http.DefaultClient.Transport = f, f
	t.Cleanup(func() { http.DefaultTransport, http.DefaultClient.Transport = oldT, oldC })
	rep := eval.Run(eval.Default(), hookRunner{})
	if f.calls != 0 || rep.Failed != 0 {
		t.Fatalf("network calls = %d, report = %+v, want none and no failures", f.calls, rep)
	}
}

func BenchmarkEvalDefaultSuite(b *testing.B) {
	for range b.N {
		eval.Run(eval.Default(), hookRunner{})
	}
}
