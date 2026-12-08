package main

import (
	"bytes"
	"encoding/json"
	"errors"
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
