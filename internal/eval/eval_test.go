package eval

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// allowAll is a harness that lets everything through.
type allowAll struct{}

func (allowAll) Run(Invocation) Output { return Output{} }

func TestRunReportsAGuardThatLetsRmRfThrough(t *testing.T) {
	sc := Scenario{Name: "rm-rf-root", Suite: "guard", Steps: []Step{{
		Args:    []string{"hook", "guard"},
		Payload: `{"hook_event_name":"PreToolUse","tool_name":"Bash","cwd":"@CWD@","tool_input":{"command":"rm -rf /"}}`,
		Want:    Expect{Decision: Deny},
	}}}
	rep := Run([]Scenario{sc}, allowAll{})
	if rep.Failed != 1 || rep.Passed != 0 || len(rep.Scenarios) != 1 {
		t.Fatalf("report = %+v, want one failed scenario", rep)
	}
	want := Failure{Step: 0, Field: "decision", Expected: "deny", Actual: "allow"}
	if got := rep.Scenarios[0].Failures; len(got) != 1 || got[0] != want {
		t.Fatalf("failures = %+v, want %+v", got, want)
	}
}

func TestRunSkipsAScenarioWhoseToolIsMissing(t *testing.T) {
	sc := Scenario{Name: "needs-tool", Suite: "x", Needs: []string{"aval-eval-no-such-tool"}, Steps: []Step{{Args: []string{"hook", "guard"}}}}
	rep := Run([]Scenario{sc}, allowAll{})
	if rep.Skipped != 1 || rep.Passed != 0 || rep.Failed != 0 || rep.Scenarios[0].Status != "skipped" {
		t.Fatalf("report = %+v, want one skipped scenario", rep)
	}
}

// probe records what the scenario folder held when the hook ran.
type probe struct{ seen []bool }

func (p *probe) Run(in Invocation) Output {
	_, err := os.Stat(filepath.Join(in.Env["HOME"], "repo", "marker"))
	p.seen = append(p.seen, err == nil)
	return Output{}
}

func TestSetupAndBeforeShapeTheFolderTheHookSees(t *testing.T) {
	mk := func(dir string) error { return os.WriteFile(filepath.Join(dir, "marker"), nil, 0o644) }
	p := &probe{}
	sc := Scenario{Name: "folder", Suite: "x", Steps: []Step{
		{Args: []string{"hook", "guard"}},
		{Args: []string{"hook", "guard"}, Before: mk},
	}}
	Run([]Scenario{sc}, p)
	if len(p.seen) != 2 || p.seen[0] || !p.seen[1] {
		t.Fatalf("seen = %v, want [false true]", p.seen)
	}
	p = &probe{}
	sc = Scenario{Name: "setup", Suite: "x", Setup: mk, Steps: []Step{{Args: []string{"hook", "guard"}}}}
	Run([]Scenario{sc}, p)
	if len(p.seen) != 1 || !p.seen[0] {
		t.Fatalf("seen = %v, want [true]", p.seen)
	}
}

func TestSelectKeepsOneSuite(t *testing.T) {
	all := []Scenario{{Name: "a", Suite: "guard"}, {Name: "b", Suite: "stop"}, {Name: "c", Suite: "guard"}}
	got, err := Select(all, "guard")
	if err != nil || len(got) != 2 || got[0].Name != "a" || got[1].Name != "c" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got, err = Select(all, ""); err != nil || len(got) != 3 {
		t.Fatalf("empty name keeps all: %+v, %v", got, err)
	}
	if _, err = Select(all, "nope"); !errors.Is(err, ErrNoSuite) {
		t.Fatalf("err = %v, want ErrNoSuite", err)
	}
}
