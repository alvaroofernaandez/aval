package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/i18n"
	"github.com/alvaroofernaandez/aval/internal/lint"
)

// hookNames is every `aval hook <name>` runHook dispatches; the hook-commands
// lint rule checks settings files against it.
var hookNames = []string{
	"lessons", "repo-profile", "relay-precompact", "relay-sessionstart", "relay-prompt", "relay-sessionend", "relay",
	"plan-gate", "rate-guard", "guard", "rtk-rewrite", "secrets-wrap", "pre-push", "fmt", "done-gate",
}

// parseLintArgs reads `[path] [--json]`; the flag may come before or after
// the one path.
func parseLintArgs(args []string, usage string) (root string, asJSON bool, err error) {
	fs := newFlagSet("lint", io.Discard)
	j := fs.Bool("json", false, "print the report as JSON")
	root = "."
	for i := 0; i < 2; i++ {
		if err := fs.Parse(args); err != nil {
			return "", false, &usageError{msg: usage + ": " + err.Error(), err: err}
		}
		if fs.NArg() == 0 || i == 1 {
			break
		}
		root, args = fs.Arg(0), fs.Args()[1:]
	}
	if fs.NArg() > 0 {
		return "", false, newUsage(fmt.Sprintf("%s: unexpected argument %q", usage, strings.Join(fs.Args(), " ")))
	}
	return root, *j, nil
}

// printLintText prints one line per finding and the summary.
func printLintText(w io.Writer, rep lint.Report, tr i18n.Translator) {
	warnings := 0
	for _, f := range rep.Findings {
		loc := f.Path
		if f.Line > 0 {
			loc = fmt.Sprintf("%s:%d", f.Path, f.Line)
		}
		if f.Severity == lint.Warning {
			warnings++
		}
		fmt.Fprintf(w, "%s: %s [%s] %s\n", loc, f.Severity, f.Rule, f.Message)
	}
	fmt.Fprintln(w, tr.T("cli.lint.summary", i18n.Args{"errors": rep.Errors(), "warnings": warnings}))
}

// runLint is `aval lint [path] [--json]`: it validates the agent configuration
// under path (default the current folder), offline, and exits 1
// (errChecksFailed) when any rule reports an error. Warnings are printed and
// do not fail. A path that cannot be read is an error, never a clean run.
func runLint(args []string, flags uiFlags, c cmdIO) error {
	ui, err := langOnlySettings(flags, c.env)
	if err != nil {
		return err
	}
	tr := i18n.New(ui.Lang)
	root, asJSON, err := parseLintArgs(args, tr.T("cli.lint.usage", nil))
	if err != nil {
		return err
	}
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return newUsage(fmt.Sprintf("%s: %s is not a folder", tr.T("cli.lint.usage", nil), root))
	}

	names := make([]string, 0, len(commands))
	for _, cmd := range commands {
		names = append(names, cmd.name)
	}
	rep := lint.Run(os.DirFS(root), lint.Rules(), lint.Options{Commands: names, Hooks: hookNames})

	if asJSON {
		if rep.Findings == nil {
			rep.Findings = []lint.Finding{}
		}
		enc := json.NewEncoder(c.stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			return err
		}
	} else {
		printLintText(c.stdout, rep, tr)
	}
	if rep.Errors() > 0 {
		return errChecksFailed
	}
	return nil
}
