package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/agent/repoprofile"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// stdinApprover asks `[y/N]` on out and reads the answer from in; anything but
// y or yes, end of input included, declines.
type stdinApprover struct {
	in  *bufio.Reader
	out io.Writer
	tr  i18n.Translator
}

func (a stdinApprover) Approve(p repoprofile.Plan) bool {
	n := 0
	for _, c := range p.Changes {
		if !c.Exists {
			n++
		}
	}
	fmt.Fprint(a.out, a.tr.T("cli.init.prompt", i18n.Args{"count": n}))
	line, _ := a.in.ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

// runInit is `aval init [--dry-run]` for the project in dir: it shows every
// proposed file as a diff and writes the new ones only after the person
// approves. Existing files are never written; their patch is shown.
func runInit(args []string, dir string, in io.Reader, out, errOut io.Writer, tr i18n.Translator) error {
	fs := newFlagSet("init", io.Discard)
	dry := fs.Bool("dry-run", false, "show the diff and write nothing")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return newUsage(tr.T("cli.init.usage", nil))
	}
	plan, err := repoprofile.Propose(dir)
	if err != nil {
		return err
	}
	for _, f := range plan.Unignored {
		fmt.Fprintln(errOut, tr.T("cli.init.unignored", i18n.Args{"path": f}))
	}
	if plan.Empty() {
		fmt.Fprintln(out, tr.T("cli.init.nothing", nil))
		return nil
	}
	for _, c := range plan.Changes {
		fmt.Fprint(out, c.Diff)
	}
	if *dry {
		fmt.Fprintln(out, tr.T("cli.init.dryrun", nil))
		return nil
	}
	written, err := repoprofile.Apply(dir, plan, stdinApprover{bufio.NewReader(in), out, tr})
	for _, path := range written {
		fmt.Fprintln(out, tr.T("cli.init.wrote", i18n.Args{"path": path}))
	}
	if err != nil {
		return err
	}
	for _, c := range plan.Changes {
		if c.Exists {
			fmt.Fprintln(out, tr.T("cli.init.patch", i18n.Args{"path": c.Path}))
		}
	}
	if len(written) == 0 && plan.Creates() {
		fmt.Fprintln(out, tr.T("cli.init.declined", nil))
	}
	return nil
}

// runInitCwd runs `aval init` on the current folder.
func runInitCwd(args []string, flags uiFlags, c cmdIO) error {
	ui, err := langOnlySettings(flags, c.env)
	if err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	return runInit(args, dir, c.stdin, c.stdout, c.stderr, i18n.New(ui.Lang))
}
