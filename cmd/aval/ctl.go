package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
	"github.com/alvaroofernaandez/aval/internal/core/genui"
	"github.com/alvaroofernaandez/aval/internal/core/worktree"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

const ctlHelp = "usage: aval ctl [--socket path] serve | ui-mcp | run [--bg] [--parent id] [--workspace id] [--restart] <cmd...> | send <id> <text> | wait [--timeout d] <id> | ls [--json] | kill [--children] <id> | task new <name> [--base b] | task ls [--json] | task rm <name> | conformance --protocol <n> <client...>"

// The exit codes of aval ctl besides 0, 1 and wait's own: a usage error, no
// core to talk to, and wait --timeout running out (timeout(1)'s code).
const (
	ctlUsage      = exitCode(2)
	ctlNotRunning = exitCode(3)
	ctlTimeout    = exitCode(124)
)

// runCtl is `aval ctl`: it drives the terminals of aval core over its socket.
func runCtl(args []string, c cmdIO) error {
	tr := i18n.New(usageLang(c.env, ""))
	fs := newFlagSet("ctl", io.Discard)
	sock := fs.String("socket", "", "the core socket")
	if err := fs.Parse(args); err != nil || fs.NArg() == 0 {
		return ctlUsageErr(c)
	}
	dir := coreStateDir(c.env)
	if *sock == "" {
		*sock = api.SocketPath(c.env, dir)
	}
	name, rest := fs.Arg(0), fs.Args()[1:]
	if handled, err := runCtlOwnCore(name, rest, dir, *sock, c, tr); handled {
		return err
	}
	cmd, ok := ctlCommands[name]
	if !ok {
		return ctlUsageErr(c)
	}
	sub := newFlagSet(name, io.Discard)
	bg := sub.Bool("bg", false, "return at once with the terminal id")
	asJSON := sub.Bool("json", false, "print JSON")
	timeout := sub.Duration("timeout", 0, "give up waiting after this long")
	parent := sub.String("parent", "", "the terminal starting this one")
	workspace := sub.String("workspace", "", "the workspace of the new terminal")
	restart := sub.Bool("restart", false, "run it again after a core restart")
	children := sub.Bool("children", false, "also stop the live sub-agents")
	if err := sub.Parse(rest); err != nil || !cmd.args(sub.NArg()) {
		return ctlUsageErr(c)
	}
	var conn *client.Conn // task works on git alone: no core needed
	if name != "task" {
		var err error
		if conn, err = client.Dial(*sock); err != nil {
			var ae *api.Error
			if errors.As(err, &ae) {
				return err
			}
			fmt.Fprintln(c.stderr, tr.T("cli.ctl.not_running", i18n.Args{"socket": *sock}))
			return ctlNotRunning
		}
		defer conn.Close()
	}
	err := cmd.run(conn, ctlArgs{sub.Args(), *bg, *asJSON, *timeout, *parent, *workspace, *children, *restart}, c)
	switch {
	case errors.Is(err, api.ErrTimeout):
		fmt.Fprintln(c.stderr, tr.T("cli.ctl.timeout", i18n.Args{"id": sub.Arg(0), "timeout": timeout.String()}))
		return ctlTimeout
	case errors.Is(err, api.ErrNotFound):
		return localizedError{err, tr.T("cli.ctl.not_found", i18n.Args{"id": sub.Arg(0)})}
	case errors.Is(err, api.ErrNotRunning):
		return localizedError{err, tr.T("cli.ctl.exited", i18n.Args{"id": sub.Arg(0)})}
	}
	return err
}

// ctlServers are the subcommands that run until their input ends or the
// process is stopped: the core itself, and the generative UI MCP server an
// agent runtime starts.
var ctlServers = map[string]func(dir, sock string, c cmdIO, tr i18n.Translator) error{
	"serve": func(dir, sock string, c cmdIO, tr i18n.Translator) error { return serveCore(dir, sock, c, tr) },
	"ui-mcp": func(_, sock string, c cmdIO, _ i18n.Translator) error {
		return genui.Serve(c.stdin, c.stdout, sock)
	},
}

// runCtlOwnCore runs the subcommands that have no core to dial first: the
// long-running ones, and conformance, which plays the core itself.
func runCtlOwnCore(name string, rest []string, dir, sock string, c cmdIO, tr i18n.Translator) (handled bool, err error) {
	if name == "conformance" {
		return true, runCtlConformance(rest, c)
	}
	serve, ok := ctlServers[name]
	if !ok {
		return false, nil
	}
	if len(rest) > 0 {
		return true, ctlUsageErr(c)
	}
	return true, serve(dir, sock, c, tr)
}

func ctlUsageErr(c cmdIO) error {
	fmt.Fprintln(c.stderr, ctlHelp)
	return ctlUsage
}

type ctlArgs struct {
	pos     []string
	bg      bool
	json    bool
	timeout time.Duration

	parent, workspace string
	children          bool
	restart           bool
}

type ctlCommand struct {
	args func(n int) bool
	run  func(*client.Conn, ctlArgs, cmdIO) error
}

var ctlCommands = map[string]ctlCommand{
	"run":  {func(n int) bool { return n > 0 }, ctlRun},
	"send": {func(n int) bool { return n >= 2 }, ctlSend},
	"wait": {func(n int) bool { return n == 1 }, func(k *client.Conn, a ctlArgs, c cmdIO) error { return ctlWait(k, a.pos[0], a.timeout, c) }},
	"ls":   {func(n int) bool { return n == 0 }, ctlLs},
	"task": {func(n int) bool { return n >= 1 }, ctlTask},
	"kill": {func(n int) bool { return n == 1 }, func(k *client.Conn, a ctlArgs, _ cmdIO) error {
		return k.Call("kill", api.KillParams{ID: a.pos[0], Children: a.children}, nil)
	}},
}

// ctlTask is task new, ls and rm in the repo holding the working directory.
// It talks to git, not to the core, so wt works with no core running; the core
// serves the same three as task.new, task.ls and task.rm.
// new prints name, path and port separated by tabs; flags may follow the name.
func ctlTask(_ *client.Conn, a ctlArgs, c cmdIO) error {
	fs := newFlagSet("task", io.Discard)
	base := fs.String("base", "", "the branch or commit the task starts from")
	asJSON := fs.Bool("json", a.json, "print JSON")
	var pos []string
	for args := a.pos[1:]; ; {
		if err := fs.Parse(args); err != nil {
			return ctlUsageErr(c)
		}
		if fs.NArg() == 0 {
			break
		}
		pos, args = append(pos, fs.Arg(0)), fs.Args()[1:]
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	switch {
	case a.pos[0] == "new" && len(pos) == 1:
		t, err := worktree.New(wd, pos[0], *base)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(c.stdout, "%s\t%s\t%d\n", t.Name, t.Path, t.Port)
		return err
	case a.pos[0] == "ls" && len(pos) == 0:
		ts, err := worktree.List(wd)
		if err != nil {
			return err
		}
		return printTasks(c, ts, *asJSON)
	case a.pos[0] == "rm" && len(pos) == 1:
		kept, err := worktree.Remove(wd, pos[0])
		if err != nil {
			return err
		}
		if kept {
			_, err = fmt.Fprintln(c.stderr, i18n.New(usageLang(c.env, "")).T("cli.ctl.branch_kept", i18n.Args{"name": pos[0]}))
		}
		return err
	}
	return ctlUsageErr(c)
}

func printTasks(c cmdIO, ts []worktree.Task, asJSON bool) error {
	if asJSON {
		infos := []api.TaskInfo{}
		for _, t := range ts {
			infos = append(infos, api.NewTaskInfo(t))
		}
		b, err := json.MarshalIndent(infos, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(c.stdout, "%s\n", b)
		return err
	}
	w := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	for _, t := range ts {
		fmt.Fprintf(w, "%s\t%d\t%s\n", t.Name, t.Port, t.Path)
	}
	return w.Flush()
}

// ctlRun starts a terminal; without --bg it waits for it like a shell does.
func ctlRun(k *client.Conn, a ctlArgs, c cmdIO) error {
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	var r api.RunResult
	if err := k.Call("run", api.RunParams{Command: a.pos, Cwd: wd, Parent: a.parent, Workspace: a.workspace, Restart: a.restart}, &r); err != nil {
		return err
	}
	if a.bg {
		fmt.Fprintln(c.stdout, r.ID)
		return nil
	}
	return ctlWait(k, r.ID, 0, c)
}

// ctlSend types the words joined by spaces and a newline, as Enter would.
func ctlSend(k *client.Conn, a ctlArgs, _ cmdIO) error {
	data := strings.Join(a.pos[1:], " ") + "\n"
	return k.Call("send", api.SendParams{ID: a.pos[0], Data: []byte(data)}, nil)
}

// ctlWait prints the end of the terminal's output and exits with its code.
func ctlWait(k *client.Conn, id string, timeout time.Duration, c cmdIO) error {
	var r api.WaitResult
	if err := k.Call("wait", api.WaitParams{ID: id, TimeoutMS: timeout.Milliseconds()}, &r); err != nil {
		return err
	}
	_, _ = c.stdout.Write(r.Tail)
	if r.ExitCode != 0 {
		return exitCode(r.ExitCode)
	}
	return nil
}

func ctlLs(k *client.Conn, a ctlArgs, c cmdIO) error {
	ts := []api.TerminalInfo{}
	if err := k.Call("ls", nil, &ts); err != nil {
		return err
	}
	if a.json {
		b, err := json.MarshalIndent(ts, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(c.stdout, "%s\n", b)
		return err
	}
	w := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, i18n.New(usageLang(c.env, "")).T("cli.ctl.ls.header", nil))
	for _, t := range ts {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", t.ID, t.State, t.ExitCode, strings.Join(t.Command, " "))
	}
	return w.Flush()
}

// coreRunsDir is the run store of `aval run`, next to core's state dir.
func coreRunsDir(env func(string) string) string {
	return filepath.Join(filepath.Dir(coreStateDir(env)), "runs")
}

// coreStateDir is model.StateDir over an injected environment.
func coreStateDir(env func(string) string) string {
	base := env("XDG_STATE_HOME")
	if !filepath.IsAbs(base) {
		home, _ := userHomeDir(env)
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "aval", "core")
}
