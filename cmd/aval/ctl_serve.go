//go:build unix || windows

package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/agentstate"
	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/secrets"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// serveCore is `aval ctl serve`: the core in the foreground until SIGINT or
// SIGTERM, which closes it cleanly (terminals killed, model snapshotted).
func serveCore(dir, sock string, c cmdIO, tr i18n.Translator) error {
	stderr := c.stderr
	home, _ := userHomeDir(c.env) // without a home, spend and the config are the defaults
	cfg, err := loadNotifyConfig(c.env, home)
	if err != nil {
		return err
	}
	notifyPath := notifyConfigPath(c.env, home)
	n := newCoreNotifier(c.env)
	mem, memStore := coreMemoryOption(c)
	s, err := api.Listen(api.Options{
		Memory: mem, MemoryStore: memStore,
		StateDir: dir, Socket: sock, Build: version, Spawn: spawnPTY, Spend: coreSpend(c.env, home), Usage: coreUsage(c, home), UsageWindow: coreUsageWindow(c, home), UsageWeek: coreUsageWeek(c, home), DeckDirs: coreDeckDirs(home), DeckSpec: coreDeckSpec, DeckCheck: deckProblems, DeckBuild: realDeckDeps().coreBuild, RunsDir: coreRunsDir(c.env), Hub: coreHub(c, home, secrets.Default),
		Notify:     &agentstate.Dispatcher{Notifier: n, Sounder: n, Config: cfg, Now: time.Now},
		NotifyPath: notifyPath,
		NotifyLoad: func() (agentstate.Config, error) { return loadNotifyConfig(c.env, home) },
		NotifySave: func(c agentstate.Config) error { return saveNotifyConfig(notifyPath, c) },
	})
	if err != nil {
		return err
	}
	defer startUpdateRefresh(c, home)()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	go func() {
		<-sig
		_ = s.Close()
	}()
	fmt.Fprintln(stderr, tr.T("cli.ctl.serving", i18n.Args{"socket": sock}))
	if err := s.Serve(); err != nil {
		_ = s.Close()
		return err
	}
	return s.Close()
}
