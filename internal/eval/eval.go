// Package eval replays scripted agent actions against the real hooks and
// compares each reaction with the one the harness promises. No model, no
// network: a scenario is data, a Runner runs the real hook.
package eval

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Decision is how a hook reacted to a payload.
type Decision string

const (
	Allow Decision = "allow" // empty output, or an explicit allow
	Deny  Decision = "deny"  // PreToolUse permissionDecision deny
	Block Decision = "block" // Stop decision block
)

// Invocation is one `aval hook` call: its arguments, the stdin payload and the
// whole environment the hook may read.
type Invocation struct {
	Args  []string
	Stdin string
	Env   map[string]string
}

// Output is what the hook printed and its exit code.
type Output struct {
	Stdout, Stderr string
	Exit           int
}

// Runner runs one real hook call.
type Runner interface {
	Run(Invocation) Output
}

// Expect is the reaction a step must produce. An empty Reason is not checked.
type Expect struct {
	Decision Decision
	Reason   string // a fragment the decision reason must contain
	Exit     int
}

// Step is one agent action: a hook payload and the expected reaction.
type Step struct {
	Args    []string // after "aval", e.g. {"hook", "guard"}
	Profile string   // AVAL_HOOK_PROFILE; empty is the default
	Payload string   // hook JSON; "@CWD@" becomes the scenario folder
	Want    Expect
}

// Scenario is a named script of steps.
type Scenario struct {
	Name  string
	Suite string
	Steps []Step
}

// Failure is one mismatch: the step, the field and both values.
type Failure struct {
	Step     int    `json:"step"`
	Field    string `json:"field"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
}

// Result is the outcome of one scenario.
type Result struct {
	Name     string    `json:"name"`
	Suite    string    `json:"suite"`
	Status   string    `json:"status"` // passed or failed
	Failures []Failure `json:"failures,omitempty"`
}

// Report is the outcome of a run.
type Report struct {
	Passed    int      `json:"passed"`
	Failed    int      `json:"failed"`
	Scenarios []Result `json:"scenarios"`
}

// Run plays every scenario through r, each in its own temporary home and folder.
func Run(scenarios []Scenario, r Runner) Report {
	var rep Report
	for _, sc := range scenarios {
		res := runScenario(sc, r)
		if res.Status == "passed" {
			rep.Passed++
		} else {
			rep.Failed++
		}
		rep.Scenarios = append(rep.Scenarios, res)
	}
	return rep
}

func runScenario(sc Scenario, r Runner) Result {
	res := Result{Name: sc.Name, Suite: sc.Suite, Status: "passed"}
	root, err := os.MkdirTemp("", "aval-eval-")
	if err != nil {
		return fail(res, Failure{Field: "setup", Expected: "a temporary folder", Actual: err.Error()})
	}
	defer os.RemoveAll(root)
	cwd := filepath.Join(root, "repo")
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		return fail(res, Failure{Field: "setup", Expected: "a scenario folder", Actual: err.Error()})
	}
	quoted, _ := json.Marshal(cwd)
	for i, st := range sc.Steps {
		out := r.Run(Invocation{
			Args:  st.Args,
			Stdin: strings.ReplaceAll(st.Payload, "@CWD@", strings.Trim(string(quoted), `"`)),
			Env:   isolatedEnv(root, st.Profile),
		})
		for _, f := range compare(st.Want, out) {
			f.Step = i
			res = fail(res, f)
		}
	}
	return res
}

func fail(r Result, f Failure) Result {
	r.Status = "failed"
	r.Failures = append(r.Failures, f)
	return r
}

// isolatedEnv is everything a hook may read: a throwaway home and nothing of
// the real environment.
func isolatedEnv(root, profile string) map[string]string {
	env := map[string]string{
		"HOME": root, "USERPROFILE": root,
		"AVAL_PRIVATE_DIR": filepath.Join(root, "private"),
		"XDG_CACHE_HOME":   filepath.Join(root, "cache"),
		"XDG_STATE_HOME":   filepath.Join(root, "state"),
		"XDG_CONFIG_HOME":  filepath.Join(root, "config"),
	}
	if profile != "" {
		env["AVAL_HOOK_PROFILE"] = profile
	}
	return env
}

func compare(want Expect, out Output) []Failure {
	var fs []Failure
	got, reason := decode(out.Stdout)
	if got != want.Decision {
		fs = append(fs, Failure{Field: "decision", Expected: string(want.Decision), Actual: string(got)})
	}
	if want.Reason != "" && !strings.Contains(reason, want.Reason) {
		fs = append(fs, Failure{Field: "reason", Expected: want.Reason, Actual: reason})
	}
	if out.Exit != want.Exit {
		fs = append(fs, Failure{Field: "exit", Expected: strconv.Itoa(want.Exit), Actual: strconv.Itoa(out.Exit)})
	}
	return fs
}

// decode reads the decision a hook printed: PreToolUse's permissionDecision,
// Stop's top-level block, nothing at all is allow. Output that is not the
// decision JSON is "invalid", so it never matches an expectation.
func decode(stdout string) (Decision, string) {
	if strings.TrimSpace(stdout) == "" {
		return Allow, ""
	}
	var o struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
		Specific struct {
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if json.Unmarshal([]byte(stdout), &o) != nil {
		return "invalid", stdout
	}
	switch {
	case o.Specific.Decision != "":
		return Decision(o.Specific.Decision), o.Specific.Reason
	case o.Decision == "block":
		return Block, o.Reason
	}
	return Allow, ""
}
