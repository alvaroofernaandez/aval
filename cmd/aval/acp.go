package main

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/acp"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/facts"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/workfacts"
)

const acpUsage = "usage: aval acp -- <agent command...>"

// runAcp runs `aval acp -- <agent>`: an ACP proxy between the editor on stdin
// and stdout and the agent it starts. The editor keeps one session id while
// the agent's session is replaced between turns when its context is full.
func runAcp(args []string, _ uiFlags, c cmdIO) error {
	if len(args) < 2 || args[0] != "--" {
		return newUsage(acpUsage)
	}
	agent := args[1:]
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
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	started := time.Now()
	cfg := acp.ProxyConfig{
		Runtime: strings.TrimSuffix(filepath.Base(agent[0]), filepath.Ext(agent[0])),
		Policy:  relayPolicy(c.env),
		Brakes:  relayBrakes(c.env),
		Log:     c.stderr,
		Facts: func() relay.Capsule {
			return relay.Capsule{Repo: facts.Repo(wd), Tree: workfacts.Tree(wd, started)}
		},
	}
	if m, err := jobManager(c.env); err == nil {
		cfg.Work = func() []string { return runningJobs(m.Ledger()) }
	}
	if store, ok := relayStore(c.env); ok {
		cfg.OnLink = func(key string, l relay.Link) { _ = store.AppendLink(key, l) }
	}
	runErr := acp.NewProxy(c.stdin, c.stdout, proc.r, proc.w, cfg).Run(ctx)
	_ = proc.stop()
	return runErr
}
