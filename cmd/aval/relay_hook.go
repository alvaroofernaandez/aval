package main

import (
	"time"

	"github.com/alvaroofernaandez/aval/internal/i18n"
	"github.com/alvaroofernaandez/aval/internal/relay"

	"github.com/alvaroofernaandez/aval/internal/relay/adapter/claudehook"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/facts"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/workfacts"
)

// relayHookRecent is how recent a journal entry must be for SessionStart to
// take it as the mod's relay of this compaction. Spike #63 S5 measured the
// SessionStart hooks 67 to 312 ms after the mod's answer.
const relayHookRecent = 10 * time.Second

// relayHook is `aval hook relay-precompact|relay-sessionstart|relay-sessionend`, ladder level 2
// of #65: the classic hooks that carry the capsule when the relay mod does
// not run. A hot path (ADR 0007): with AVAL_RELAY other than 1 it reads
// nothing and prints nothing; it never fails the compaction.
func relayHook(name string, c cmdIO) {
	if c.env("AVAL_RELAY") != "1" {
		return
	}
	if name == "relay-prompt" {
		relayPrompt(c)
		return
	}
	opt := claudehook.Options{Repo: facts.Repo, CapsuleTokens: relayPolicy(c.env).CapsuleTokens, Now: time.Now(), Owner: facts.OwnerID, Plans: workfacts.Plans, Tree: workfacts.Tree}
	if store, ok := relayStore(c.env); ok {
		opt.Handoff, opt.Calibration = store, store
		opt.Quality = func(session string, q claudehook.Quality) { recordQuality(store, session, q, time.Now()) }
		opt.Paused = func(dir string) bool { return store.Paused(repoRootOr(dir)) }
		opt.Relayed = name == "relay-sessionstart" && store.RelayedSince(time.Now().Add(-relayHookRecent))
	}
	switch name {
	case "relay-precompact":
		claudehook.PreCompact(c.stdin, c.stdout, opt)
		return
	case "relay-sessionend":
		claudehook.SessionEnd(c.stdin, opt)
		return
	}
	claudehook.SessionStart(c.stdin, c.stdout, opt)
}

// triggerQuality is the trigger of the metrics line of post-relay proxies.
const triggerQuality = "quality"

// recordQuality journals what the model did in its first tool calls after a
// relay. A write failure changes nothing.
func recordQuality(store statefs.Store, session string, q claudehook.Quality, now time.Time) {
	repo, _ := relayRoot()
	_ = store.AppendMetric(statefs.Metric{
		At: now, Session: session, Trigger: triggerQuality, Action: "post-relay", Repo: repo,
		Quality: &statefs.QualityStats{Calls: q.Calls, Rereads: q.Rereads, Repeats: q.Repeats},
	})
}

// repoRootOr is the repository root of dir, or dir outside a repository.
func repoRootOr(dir string) string {
	if root := facts.Root(dir); root != "" {
		return root
	}
	return dir
}

// relayCacheTTL is the prompt cache lifetime the prompt hook assumes: the
// hook input does not carry the runtime's, and the one hour cache is what
// the relay cost model measures against.
const relayCacheTTL = time.Hour

// relayPrompt is `aval hook relay-prompt` (UserPromptSubmit): it blocks a
// prompt that would re-bill a big context on a cold cache, and warns when a
// warm context is big. Messages follow AVAL_LANG, never the config file.
func relayPrompt(c cmdIO) {
	tr := i18n.New(i18n.Select(c.env("AVAL_LANG"), c.env))
	say := func(key string) func(int, time.Duration) string {
		return func(tokens int, idle time.Duration) string {
			return tr.T(key, i18n.Args{"tokens": relay.Tokens(tokens), "idle": idle.Round(time.Minute).String()})
		}
	}
	opt := claudehook.PromptOptions{
		Policy: relayPolicy(c.env), Now: time.Now(), CacheTTL: relayCacheTTL,
		Block: say(i18n.Key("cli.relay.prompt.block")), Warn: say(i18n.Key("cli.relay.prompt.warn")),
	}
	if store, ok := relayStore(c.env); ok {
		opt.Blocks = store
		opt.Paused = func(dir string) bool { return store.Paused(repoRootOr(dir)) }
	}
	claudehook.Prompt(c.stdin, c.stdout, opt)
}
