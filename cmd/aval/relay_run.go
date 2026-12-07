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
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/acp"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/facts"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/workfacts"
)

const relayRunUsage = "usage: aval relay run [--task <text>] [--approve] -- <agent command...>"

// agentProc is a started ACP agent: its output, its input and how to end it.
type agentProc struct {
	r    io.Reader
	w    io.WriteCloser
	stop func() error // closes the agent's input and waits for it to exit
}

// startAgent runs argv in dir with its stdin and stdout as the ACP stream.
func startAgent(argv []string, dir string, stderr io.Writer) (agentProc, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Stderr = dir, stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return agentProc{}, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return agentProc{}, err
	}
	if err := cmd.Start(); err != nil {
		return agentProc{}, err
	}
	stop := func() error {
		_ = in.Close()
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			return <-done
		}
	}
	return agentProc{r: out, w: in, stop: stop}, nil
}

// relayRunArgs splits `[--task <text>] [--approve] -- <agent...>`.
func relayRunArgs(args []string) (task string, approve bool, agent []string, err error) {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--":
			return task, approve, args[i+1:], nil
		case a == "--approve":
			approve = true
		case a == "--task" && i+1 < len(args):
			task = args[i+1]
			i++
		default:
			return "", false, nil, newUsage(relayRunUsage)
		}
	}
	return "", false, nil, newUsage(relayRunUsage)
}

// relayRun runs `aval relay run`: a headless task through an ACP agent that
// is relayed into a new session each time it crosses the threshold (T2).
func relayRun(args []string, c cmdIO) error {
	task, approve, agent, err := relayRunArgs(args)
	if err != nil || len(agent) == 0 {
		return newUsage(relayRunUsage)
	}
	if task == "" {
		b, err := io.ReadAll(io.LimitReader(c.stdin, maxRelayInput))
		if err != nil {
			return err
		}
		task = strings.TrimSpace(string(b))
	}
	if task == "" {
		return newUsage(relayRunUsage)
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	start := c.agent
	if start == nil {
		start = startAgent
	}
	proc, err := start(agent, wd, c.stderr)
	if err != nil {
		return fmt.Errorf("relay run: %w", err)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	runErr := acp.NewDriver(proc.r, proc.w, relayRunConfig(agent[0], wd, approve, c)).Run(ctx, task)
	if err := proc.stop(); runErr == nil && err != nil && !errors.Is(err, io.EOF) {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			runErr = err
		}
	}
	return runErr
}

// relayRunConfig wires the driver to this machine: the thresholds from the
// environment, the aval MCP server in every session, the chain on disk, the
// running jobs and the repository facts in every capsule.
func relayRunConfig(agent, wd string, approve bool, c cmdIO) acp.Config {
	started := time.Now()
	cfg := acp.Config{
		Runtime: strings.TrimSuffix(filepath.Base(agent), filepath.Ext(agent)),
		Cwd:     wd,
		Policy:  relayPolicy(c.env),
		Brakes:  relayBrakes(c.env),
		Approve: approve,
		Log:     c.stderr,
		Facts: func() relay.Capsule {
			return relay.Capsule{Repo: facts.Repo(wd), Tree: workfacts.Tree(wd, started)}
		},
	}
	if exe, err := os.Executable(); err == nil {
		cfg.MCP = []acp.MCPServer{{Name: "aval", Command: exe, Args: []string{"relay", "mcp"}, Env: []acp.EnvVar{}}}
	}
	if m, err := jobManager(c.env); err == nil {
		cfg.Work = func() []string { return runningJobs(m.Ledger()) }
	}
	if store, ok := relayStore(c.env); ok {
		cfg.OnLink = func(key string, l relay.Link) { _ = store.AppendLink(key, l) }
	}
	return cfg
}

// runningJobs is one line per job still running: what the new session must
// not start again.
func runningJobs(l relay.Ledger) []string {
	var out []string
	for _, j := range l.Jobs {
		if j.State == relay.JobRunning {
			out = append(out, fmt.Sprintf("%s %s is running: read it with `aval job tail %s`, do not start it again", j.Kind, j.ID, j.ID))
		}
	}
	return out
}
