package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/alvaroofernaandez/aval/internal/agent/contextport"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// contextBenchEnv is what `aval bench context` runs on; tests inject a simulated one.
type contextBenchEnv struct {
	filter contextport.OutputFilter
	run    contextport.Runner
	seed   func(ctx context.Context, run contextport.Runner, dir string) error
	corpus []string
}

// runBenchContext is `aval bench context [--runs N] [--json]`: the fixed corpus
// in a seeded temporary repository, with and without the rtk filter, under a
// throwaway HOME so rtk's history database is never the user's. It reads no
// config and exits 0: there is no budget, only the numbers the ADR cites.
func runBenchContext(args []string, flags uiFlags, c cmdIO) error {
	home, err := os.MkdirTemp("", "aval-bench-context-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	run := contextport.ExecRunner("HOME="+home, "USERPROFILE="+home, "XDG_DATA_HOME="+home, "XDG_CONFIG_HOME="+home)
	return runBenchContextWith(args, flags, c, contextBenchEnv{
		filter: contextport.Select(run), run: run, seed: contextport.SeedRepo, corpus: contextport.Corpus,
	})
}

func runBenchContextWith(args []string, flags uiFlags, c cmdIO, env contextBenchEnv) error {
	ui, err := langOnlySettings(flags, c.env)
	if err != nil {
		return err
	}
	tr := i18n.New(ui.Lang)
	usage := tr.T("cli.bench.context.usage", nil)

	fs := newFlagSet("bench context", io.Discard)
	runs := fs.Int("runs", 5, "timed runs per command, after one warm-up")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	if err := fs.Parse(args); err != nil {
		return &usageError{msg: usage + ": " + err.Error(), err: err}
	}
	if *runs < 1 || fs.NArg() > 0 {
		return newUsage(usage)
	}

	repo, err := os.MkdirTemp("", "aval-bench-repo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(repo)
	ctx := context.Background()
	if err := env.seed(ctx, env.run, repo); err != nil {
		return err
	}
	rep, err := contextport.Bench(ctx, env.filter, env.run, repo, env.corpus, *runs)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(c.stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	return renderBenchContext(c.stdout, rep, strings.TrimSpace(env.filter.Version()), tr)
}

func renderBenchContext(w io.Writer, rep *contextport.Report, version string, tr i18n.Translator) error {
	name := rep.Filter
	if version != "" { // a tool's own version line already names the tool
		name = version
	}
	fmt.Fprintln(w, tr.T("cli.bench.context.filter", i18n.Args{"name": name}))
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join([]string{tr.T("cli.bench.col.target", nil), "RAW B", "FILTERED B", "SAVED %", "RAW ms", "FILTERED ms"}, "\t"))
	for _, r := range rep.Rows {
		fmt.Fprintf(tw, "%s\t%d\t%d\t%.1f\t%.1f\t%.1f\n", r.Command, r.RawBytes, r.FilteredBytes, r.SavedPct(), r.RawMs, r.FilteredMs)
	}
	return tw.Flush()
}
