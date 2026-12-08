package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/eval"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// hookRunner runs the real `aval hook` code through the run seam: the same
// dispatch the binary uses, with only the environment the scenario gives.
type hookRunner struct{}

func (hookRunner) Run(in eval.Invocation) eval.Output {
	var out, errb bytes.Buffer
	code := run(in.Args, strings.NewReader(in.Stdin), &out, &errb, func(k string) string { return in.Env[k] })
	return eval.Output{Stdout: out.String(), Stderr: errb.String(), Exit: code}
}

// runEval is `aval eval [--suite X] [--json]`: it replays the default suite of
// scripted agent actions against the real hooks and exits 1 (errChecksFailed)
// when a scenario's reaction differs from the expected one. No network, no model.
func runEval(args []string, flags uiFlags, c cmdIO) error {
	ui, err := langOnlySettings(flags, c.env)
	if err != nil {
		return err
	}
	return runEvalWith(args, c, hookRunner{}, i18n.New(ui.Lang))
}

func runEvalWith(args []string, c cmdIO, r eval.Runner, tr i18n.Translator) error {
	fs := newFlagSet("eval", io.Discard)
	asJSON := fs.Bool("json", false, "print the report as JSON")
	suite := fs.String("suite", "", "run only this suite")
	usage := tr.T("cli.eval.usage", nil)
	if err := fs.Parse(args); err != nil {
		return &usageError{msg: usage + ": " + err.Error(), err: err}
	}
	if fs.NArg() > 0 {
		return newUsage(fmt.Sprintf("%s: unexpected argument %q", usage, strings.Join(fs.Args(), " ")))
	}
	scenarios, err := eval.Select(eval.Default(), *suite)
	if err != nil {
		return err
	}
	rep := eval.Run(scenarios, r)
	if *asJSON {
		enc := json.NewEncoder(c.stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			return err
		}
	} else {
		printEvalText(c.stdout, rep, tr)
	}
	if rep.Failed > 0 {
		return errChecksFailed
	}
	return nil
}

func printEvalText(w io.Writer, rep eval.Report, tr i18n.Translator) {
	for _, s := range rep.Scenarios {
		fmt.Fprintf(w, "%-6s %s/%s\n", s.Status, s.Suite, s.Name)
		for _, f := range s.Failures {
			fmt.Fprintf(w, "       step %d %s: expected %s, actual %s\n", f.Step, f.Field, f.Expected, f.Actual)
		}
	}
	fmt.Fprintln(w, tr.T("cli.eval.summary", i18n.Args{"passed": rep.Passed, "failed": rep.Failed, "skipped": rep.Skipped}))
}
