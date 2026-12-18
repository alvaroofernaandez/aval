package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
	corerun "github.com/alvaroofernaandez/aval/internal/core/run"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

const runHelp = "usage: aval run [--socket path] [--agent cmd] --task <odd/tasks/file.md[#T3]> | --list | --stop <id> | --clean"

// runTask is `aval run`: it starts the agent on a task item in its own
// worktree and follows it until it is done or blocked, or manages the runs.
func runTask(args []string, c cmdIO) error {
	tr := i18n.New(usageLang(c.env, ""))
	fs := newFlagSet("run", io.Discard)
	task := fs.String("task", "", "the plan file, or one item of it: odd/tasks/x.md#T3")
	agent := fs.String("agent", "claude", "the agent command; the task is its last argument")
	list := fs.Bool("list", false, "list the runs")
	stop := fs.String("stop", "", "stop the run with this id")
	clean := fs.Bool("clean", false, "remove finished runs whose worktree has no changes")
	sock := fs.String("socket", "", "the core socket")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		fmt.Fprintln(c.stderr, runHelp)
		return ctlUsage
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	dir := coreStateDir(c.env)
	if *sock == "" {
		*sock = api.SocketPath(c.env, dir)
	}
	cores := coreAgents{*sock}
	transcripts := "" // no home: the run records no test counts, it still runs
	if home, err := userHomeDir(c.env); err == nil {
		transcripts = filepath.Join(home, ".claude", "projects")
	}
	r := &corerun.Runner{
		Transcripts: transcripts,
		Store:       corerun.Store{Dir: coreRunsDir(c.env)},
		Worktrees:   corerun.Git{Dir: wd},
		Agents:      cores,
		Notifier:    desktopNotifier{c},
		Agent:       strings.Fields(*agent),
	}
	switch {
	case *list:
		return runList(r.Store, c, tr)
	case *clean:
		return runClean(r, c, tr)
	case *stop != "":
		return notRunning(r.Stop(*stop), *sock, c, tr)
	case *task != "" && len(r.Agent) > 0:
		return notRunning(runStart(r, *task, c, tr), *sock, c, tr)
	}
	fmt.Fprintln(c.stderr, runHelp)
	return ctlUsage
}

// notRunning turns an unreachable core into the exit code ctl uses.
func notRunning(err error, sock string, c cmdIO, tr i18n.Translator) error {
	if errors.Is(err, errNoCore) {
		fmt.Fprintln(c.stderr, tr.T("cli.ctl.not_running", i18n.Args{"socket": sock}))
		return ctlNotRunning
	}
	return err
}

func runStart(r *corerun.Runner, task string, c cmdIO, tr i18n.Translator) error {
	file, id, _ := strings.Cut(task, "#")
	started, err := r.Start(file, id)
	if err != nil {
		return err
	}
	fmt.Fprintln(c.stdout, tr.T("cli.run.started", i18n.Args{"id": started.ID, "path": started.Path}))
	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stopSignals()
	if err := r.Track(ctx, started.ID); err != nil {
		return err
	}
	end, err := r.Store.Load(started.ID)
	if err != nil {
		return err
	}
	if end.State.Active() && end.State != corerun.Blocked { // interrupted: the agent goes on
		fmt.Fprintln(c.stdout, tr.T("cli.run.detached", i18n.Args{"id": end.ID}))
		return nil
	}
	fmt.Fprintln(c.stdout, tr.T("cli.run.finished", i18n.Args{"id": end.ID, "state": string(end.State)}))
	if end.State == corerun.Done {
		fmt.Fprint(c.stdout, diffSummary(end.Path))
		return nil
	}
	return exitCode(1)
}

// diffSummary is what the worktree changed, for the review that follows.
func diffSummary(path string) string {
	var b strings.Builder
	for _, args := range [][]string{{"diff", "--stat", "HEAD"}, {"status", "--short"}} {
		out, _ := exec.Command("git", append([]string{"-C", path}, args...)...).Output()
		b.Write(out)
	}
	return b.String()
}

func runList(s corerun.Store, c cmdIO, tr i18n.Translator) error {
	runs, err := s.List()
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, tr.T("cli.run.list.header", nil))
	for _, r := range runs {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.ID, r.State, r.Terminal, r.Path)
	}
	return w.Flush()
}

func runClean(r *corerun.Runner, c cmdIO, tr i18n.Translator) error {
	removed, kept, err := r.Clean()
	for _, id := range removed {
		fmt.Fprintln(c.stdout, tr.T("cli.run.removed", i18n.Args{"id": id}))
	}
	for _, id := range kept {
		fmt.Fprintln(c.stdout, tr.T("cli.run.kept", i18n.Args{"id": id}))
	}
	return err
}

// errNoCore is a socket nobody listens on.
var errNoCore = errors.New("aval core is not running")

// coreAgents is corerun.Agents over the core's socket.
type coreAgents struct{ sock string }

func (a coreAgents) dial() (*client.Conn, error) {
	k, err := client.Dial(a.sock)
	var ae *api.Error
	if err != nil && !errors.As(err, &ae) {
		return nil, errors.Join(errNoCore, err)
	}
	return k, err
}

func (a coreAgents) Start(cmd []string, cwd, workspace string) (string, error) {
	k, err := a.dial()
	if err != nil {
		return "", err
	}
	defer k.Close()
	var res api.RunResult
	err = k.Call("run", api.RunParams{Command: cmd, Cwd: cwd, Workspace: workspace}, &res)
	return res.ID, err
}

func (a coreAgents) Stop(terminal string) error {
	k, err := a.dial()
	if err != nil {
		return err
	}
	defer k.Close()
	err = k.Call("kill", api.KillParams{ID: terminal}, nil)
	if errors.Is(err, api.ErrNotRunning) || errors.Is(err, api.ErrNotFound) {
		return nil // already gone
	}
	return err
}

// Watch reports the agent states of terminal on one connection and its exit,
// from wait, on another.
func (a coreAgents) Watch(ctx context.Context, terminal string, on func(corerun.Event)) error {
	sub, err := a.dial()
	if err != nil {
		return err
	}
	wait, err := a.dial()
	if err != nil {
		sub.Close()
		return err
	}
	go func() { // closing the connections ends their blocking reads
		<-ctx.Done()
		sub.Close()
		wait.Close()
	}()
	defer sub.Close()
	defer wait.Close()
	if err := sub.Subscribe(terminal); err != nil {
		return err
	}
	go func() {
		for {
			e, err := sub.Next()
			if err != nil {
				return
			}
			if e.Event == api.EvAgentState {
				on(corerun.Event{State: e.State})
			}
		}
	}()
	var res api.WaitResult
	if err := wait.Call("wait", api.WaitParams{ID: terminal}, &res); err != nil {
		return err
	}
	on(corerun.Event{Exited: true, Code: res.ExitCode})
	return nil
}

// desktopNotifier is corerun.Notifier as an OS notification; a failure to show it
// never fails a run.
type desktopNotifier struct{ c cmdIO }

func (n desktopNotifier) Notify(text string) error {
	showNotification(n.c, text)
	return nil
}
