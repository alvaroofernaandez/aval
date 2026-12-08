package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/budget"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// benchMeasure builds the runner for a throwaway home; tests inject a fake.
type benchMeasure func(home string) budget.Measure

// runBench is `aval bench [--runs N] [--only zsh|hooks|statusline|doctor|sync] [--json]`: it
// invokes this very binary the way an agent does, in a temporary HOME, and
// exits 1 when any p95 is over its budget. It reads no config and no repo.
func runBench(args []string, flags uiFlags, c cmdIO) error {
	return runBenchWith(args, flags, c, func(home string) budget.Measure {
		exe, err := os.Executable()
		if err != nil {
			return func(budget.Target) (time.Duration, error) { return 0, err }
		}
		return budget.ExecMeasure(exe, home, 2*time.Second)
	})
}

func runBenchWith(args []string, flags uiFlags, c cmdIO, mk benchMeasure) error {
	if len(args) > 0 && args[0] == "context" {
		return runBenchContext(args[1:], flags, c)
	}
	return runBenchHooks(args, flags, c, mk)
}

func runBenchHooks(args []string, flags uiFlags, c cmdIO, mk benchMeasure) error {
	ui, err := langOnlySettings(flags, c.env)
	if err != nil {
		return err
	}
	tr := i18n.New(ui.Lang)
	usage := tr.T("cli.bench.usage", nil)

	fs := newFlagSet("bench", io.Discard)
	runs := fs.Int("runs", 20, "executions per target, after one warm-up")
	only := fs.String("only", "", "measure one group: zsh, hooks, statusline, doctor or sync")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	if err := fs.Parse(args); err != nil {
		return &usageError{msg: usage + ": " + err.Error(), err: err}
	}
	if *runs < 1 || fs.NArg() > 0 {
		return newUsage(usage)
	}

	home, err := os.MkdirTemp("", "aval-bench-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	if err := budget.SeedBenchRepo(home); err != nil {
		return err
	}

	rep, err := budget.Bench(budget.BenchOptions{
		Runs: *runs, Only: *only,
		Targets: budget.BenchTargets(home, 20*time.Millisecond),
		Measure: mk(home),
	})
	if errors.Is(err, budget.ErrUnknownGroup) {
		return &usageError{msg: tr.T("cli.bench.unknown_group", i18n.Args{"group": *only}), err: err}
	}
	if err != nil {
		return err
	}
	if *asJSON {
		err = budget.RenderBenchJSON(c.stdout, rep)
	} else {
		err = renderBench(c.stdout, rep, tr)
	}
	if err != nil {
		return err
	}
	if rep.Over {
		return errChecksFailed
	}
	return nil
}

func renderBench(w io.Writer, rep *budget.BenchReport, tr i18n.Translator) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join([]string{
		tr.T("cli.bench.col.target", nil), "P50 ms", "P95 ms", "MAX ms",
		tr.T("cli.bench.col.budget", nil), tr.T("cli.bench.col.status", nil),
	}, "\t"))
	for _, r := range rep.Rows {
		status := tr.T("cli.bench.status.ok", nil)
		switch {
		case r.Skipped:
			status = tr.T("cli.bench.status.skipped", nil)
		case r.Over:
			status = tr.T("cli.bench.status.over", nil)
		}
		fmt.Fprintf(tw, "%s\t%.1f\t%.1f\t%.1f\t%g ms\t%s\n", r.Name, r.P50Ms, r.P95Ms, r.MaxMs, r.BudgetMs, status)
	}
	return tw.Flush()
}
