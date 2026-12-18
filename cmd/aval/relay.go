package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/appdirs"
	"github.com/alvaroofernaandez/aval/internal/i18n"
	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/claudemod"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/facts"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

const relayUsage = "usage: aval relay status|log|doctor [--json] | pause|resume [--print]|enable|disable | note on|off | mcp | appserver [--sock <path>] [--thread <id>] [--text <capsule>] [--compact] | run [--task <text>] [--approve] -- <agent...> | simulate [--since 14d] [--sweep hard,coldmin] [--json] | compact|commit|notify|note|boundary"

// Reasons only the command gives (the core's are in package relay).
const (
	reasonDisabled = "disabled" // AVAL_RELAY=0
	reasonLocked   = "locked"   // another relay of the session is running
	reasonNoState  = "no_state" // no state directory: nothing can be recorded
	reasonState    = "state"    // the state directory failed
)

// maxRelayInput bounds what compact reads from the mod.
const maxRelayInput = 64 << 20

// relayLockTTL is how long a session lock counts as held. A compact answers
// in milliseconds and the mod gives it a timeout well under this, so an older
// lock belongs to a process that died.
const relayLockTTL = 30 * time.Second

// chainKey is where the relay chain of a session lives: per worktree under a
// worktree host (Conductor), so the epochs of one workspace share their brakes.
func chainKey(env func(string) string, session string) string {
	return relay.DetectHost(env).ChainKey(session)
}

// relayClock is the relay's clock; tests replace it to measure durations.
var relayClock = time.Now

// runRelay runs `aval relay <sub>`.
func runRelay(sub []string, flags uiFlags, c cmdIO) error {
	if len(sub) > 0 && (sub[0] == "run" || sub[0] == "appserver" || sub[0] == "simulate") {
		return relayWithArgs(sub[0], sub[1:], c)
	}
	if len(sub) == 2 {
		return relayFlagged(sub, flags, c)
	}
	if len(sub) != 1 {
		return newUsage(relayUsage)
	}
	switch sub[0] {
	case "mcp":
		return relayMCP(c)
	case "status", "log":
		return relayReport(sub[0], false, flags, c)
	case "doctor":
		return relayDoctorCmd(false, flags, c)
	case "pause", "resume":
		return relaySetPaused(sub[0] == "pause", flags, c)
	case "enable", "disable":
		return relaySetEnabled(sub[0] == "enable", flags, c)
	}
	if hook, ok := relayHooks[sub[0]]; ok {
		return hook(c)
	}
	return newUsage(relayUsage)
}

// relayHooks are the subcommands the mod and the hooks call: hot paths that
// read no config.
var relayHooks = map[string]func(cmdIO) error{
	"compact": relayCompact, "boundary": relayBoundary, "notify": relayNotify,
	"note": relayNote, "commit": relayCommit,
}

// relayWithArgs runs the subcommands that take a free-form argument list.
func relayWithArgs(name string, args []string, c cmdIO) error {
	switch name {
	case "run":
		return relayRun(args, c)
	case "simulate":
		return relaySimulate(args, c)
	}
	return relayAppServer(args, c)
}

// relayFlagged runs the two-word forms: `<report> --json` and `resume --print`.
func relayFlagged(sub []string, flags uiFlags, c cmdIO) error {
	switch {
	case sub[1] == "--json":
		return relayReport(sub[0], true, flags, c)
	case sub[0] == "resume" && sub[1] == "--print":
		return relayResumePrint(c)
	// One-word `note` is the hook (relayNote); `note on|off` is the switch.
	case sub[0] == "note" && (sub[1] == "on" || sub[1] == "off"):
		return relayNoteCmd(sub[1] == "on", flags, c)
	}
	return newUsage(relayUsage)
}

// relaySetPaused pauses or resumes the relay for the repository that holds
// the working directory (the directory itself outside a repository).
func relaySetPaused(on bool, flags uiFlags, c cmdIO) error {
	ui, err := langOnlySettings(flags, c.env)
	if err != nil {
		return err
	}
	store, ok := relayStore(c.env)
	if !ok {
		return errNoRelayState
	}
	root, err := relayRoot()
	if err != nil {
		return err
	}
	if err := store.SetPaused(root, on); err != nil {
		return err
	}
	key := i18n.Key("cli.relay.resumed")
	if on {
		key = i18n.Key("cli.relay.paused")
	}
	_, err = fmt.Fprintln(c.stdout, i18n.New(ui.Lang).T(key, i18n.Args{"repo": root}))
	return err
}

// relayRoot is the repository root of the working directory, or the
// directory itself outside a repository.
func relayRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return relayRootOf(wd), nil
}

// relayRootOf is the repository holding wd, or wd outside one.
func relayRootOf(wd string) string {
	if root := facts.Root(wd); root != "" {
		return root
	}
	return wd
}

// relayCompact answers the mod's session.compact. It is a hook path: it reads
// no config, starts no process and touches no network, and whatever goes
// wrong it answers passthrough with exit 0, so Claude Code compacts as usual.
func relayCompact(c cmdIO) error {
	out, err := json.Marshal(compactAnswer(c))
	if err != nil {
		out = []byte(`{"version":1,"action":"passthrough"}`)
	}
	_, err = c.stdout.Write(append(out, '\n'))
	return err
}

func passthrough(reason string) relay.Response {
	return relay.Response{Version: relay.ProtocolVersion, Action: relay.AnswerPassthrough, Reason: reason}
}

// readCompactRequest reads and checks the mod's envelope; a non-empty reason
// means answer passthrough.
func readCompactRequest(c cmdIO) (relay.Request, string) {
	if c.env("AVAL_RELAY") == "0" {
		return relay.Request{}, reasonDisabled
	}
	raw, err := io.ReadAll(io.LimitReader(c.stdin, maxRelayInput))
	if err != nil {
		return relay.Request{}, relay.ReasonMalformed
	}
	req, err := claudemod.Decode(raw)
	if err != nil {
		return relay.Request{}, relay.ReasonMalformed
	}
	if req.Version != relay.ProtocolVersion {
		return relay.Request{}, relay.ReasonVersion
	}
	return req, ""
}

func compactAnswer(c cmdIO) relay.Response {
	req, reason := readCompactRequest(c)
	if reason != "" {
		return passthrough(reason)
	}
	store, ok := relayStore(c.env)
	if !ok {
		return passthrough(reasonNoState)
	}
	resp := answerWith(store, req, c.env)
	if req.Event == "compact" && resp.Action != relay.AnswerReplace {
		logAnswer(store, req, resp, time.Now())
	}
	return resp
}

func answerWith(store statefs.Store, req relay.Request, env func(string) string) relay.Response {
	start := relayClock()
	if root, err := relayRoot(); err == nil && store.Paused(root) {
		return passthrough(reasonPaused)
	}
	logMod(store, req, time.Now())
	release, err := store.Lock(req.SessionID)
	switch {
	case errors.Is(err, statefs.ErrLocked):
		return passthrough(reasonLocked)
	case errors.Is(err, statefs.ErrBadSessionID):
		return passthrough(relay.ReasonMalformed)
	case err != nil:
		return passthrough(reasonState)
	}
	defer release()

	chain, err := store.ReadChain(chainKey(env, req.SessionID))
	if err != nil {
		return passthrough(reasonState)
	}
	req.Chain = chain.Links
	if wd, err := os.Getwd(); err == nil {
		req.Capsule.Repo = facts.Repo(wd)
	}
	if n, ok := store.ReadNote(req.SessionID); ok && relay.NoteSkip(n.TokensAt, req.Reading.Tokens, relay.NoteRateUnknown) == "" {
		req.Capsule.Note = n.Text
	}
	in, err := json.Marshal(req)
	if err != nil {
		return passthrough(relay.ReasonMalformed)
	}
	var resp relay.Response
	if err := json.Unmarshal(relay.Handle(in, relayPolicy(env), relayBrakes(env)), &resp); err != nil {
		return passthrough(relay.ReasonMalformed)
	}
	if resp.Action == relay.AnswerReplace {
		recordRelay(store, req, resp, chainKey(env, req.SessionID), start, relayClock().Sub(start))
	}
	if req.Event == "measure" {
		logMeasure(store, req, resp.Action, time.Now())
	}
	return resp
}

// logMod journals what the mod reports of a compaction the host refused, so
// `aval relay log` shows it. A write failure changes nothing.
func logMod(store statefs.Store, req relay.Request, now time.Time) {
	if req.Event != "compact_refused" {
		return
	}
	reason := strings.Join(strings.Fields(req.Detail), " ")
	if r := []rune(reason); len(r) > maxRefusalRunes {
		reason = string(r[:maxRefusalRunes])
	}
	repo, _ := relayRoot()
	_ = store.AppendMetric(statefs.Metric{
		At: now, Session: req.SessionID, Trigger: "plugin", Action: "refused: " + reason,
		Source: req.Reading.Source, Before: req.Reading.Tokens, Repo: repo,
	})
}

// logAnswer journals a compact answer other than replace, with its reason, so
// a compaction aval let run natively shows why in `aval relay log` (#348).
func logAnswer(store statefs.Store, req relay.Request, resp relay.Response, now time.Time) {
	action := resp.Action
	if resp.Reason != "" {
		action += " (" + resp.Reason + ")"
	}
	repo, _ := relayRoot()
	_ = store.AppendMetric(statefs.Metric{
		At: now, Session: req.SessionID, Trigger: req.Trigger, Action: action,
		Source: req.Reading.Source, Before: req.Reading.Tokens, Repo: repo,
		Brake: brakeOf(resp.Reason),
	})
}

// brakePrefix starts the reason of an answer a brake refused.
const brakePrefix = "brake:"

// brakeOf is the brake named by an answer reason, or "".
func brakeOf(reason string) string {
	b, _ := strings.CutPrefix(reason, brakePrefix)
	if b == reason {
		return ""
	}
	return b
}

// tailTokens is the size of the messages a replace keeps.
func tailTokens(req relay.Request, keep []string) int {
	kept := make(map[string]bool, len(keep))
	for _, h := range keep {
		kept[h] = true
	}
	n := 0
	for _, m := range req.Messages {
		if kept[m.Handle] {
			n += m.Tokens
		}
	}
	return n
}

// logMeasure journals a turn-boundary measure answer with the window aval
// read: a window that is the model's, not the compaction window, shows here.
func logMeasure(store statefs.Store, req relay.Request, action string, now time.Time) {
	repo, _ := relayRoot()
	_ = store.AppendMetric(statefs.Metric{
		At: now, Session: req.SessionID, Trigger: "measure",
		Action: action + " (window " + relay.Tokens(req.Reading.Window) + ")",
		Source: req.Reading.Source, Before: req.Reading.Tokens, Repo: repo,
	})
}

const maxRefusalRunes = 160

// avalStateDir is aval's state directory: aval under the state base of
// internal/appdirs, as the lessons hook keeps its state.
func avalStateDir(getenv func(string) string) (string, bool) {
	home, err := userHomeDir(getenv)
	if (err != nil || home == "") && getenv("XDG_STATE_HOME") == "" {
		return "", false
	}
	return filepath.Join(appdirs.Env{Getenv: getenv, Home: home, GOOS: runtime.GOOS}.State(), "aval"), true
}

// relayStore is the relay state under aval's state directory, in relay/.
func relayStore(getenv func(string) string) (statefs.Store, bool) {
	dir, ok := avalStateDir(getenv)
	if !ok {
		return statefs.Store{}, false
	}
	now := time.Now()
	return statefs.Store{
		Dir:   filepath.Join(dir, "relay"),
		PID:   os.Getpid(),
		Start: now.UnixNano(),
		Alive: func(_ int, start int64) bool { return now.Sub(time.Unix(0, start)) < relayLockTTL },
	}, true
}

// relayPolicy is the default policy with the thresholds the environment sets
// (D3 of odd/tasks/relay.md: env only, never the config). A value that is not
// a positive integer keeps the default.
func relayPolicy(getenv func(string) string) relay.Policy {
	p := relay.DefaultPolicy()
	for key, field := range map[string]*int{
		"AVAL_RELAY_SOFT_TOKENS":     &p.SoftTokens,
		"AVAL_RELAY_HARD_TOKENS":     &p.HardTokens,
		"AVAL_RELAY_COLD_MIN_TOKENS": &p.ColdMinTokens,
		"AVAL_RELAY_BOUNDARY_TOKENS": &p.BoundaryTokens,
	} {
		if n, err := strconv.Atoi(getenv(key)); err == nil && n > 0 {
			*field = n
		}
	}
	return p
}

// recordRelay journals the answer, extends the chain and updates the summary
// the status line reads. A failure here does not change the answer.
func recordRelay(store statefs.Store, req relay.Request, resp relay.Response, chain string, now time.Time, took time.Duration) {
	repo, _ := relayRoot()
	_ = store.Prepare(req.SessionID, statefs.Entry{
		Trigger: req.Trigger, Action: resp.Action, Source: req.Reading.Source, Floor: req.Reading.Floor,
		TokensBefore: req.Reading.Tokens, At: now, Repo: repo,
		RelayMs: int(took.Milliseconds()), CapsuleTokens: relay.EstimateTokens(resp.Capsule), TailTokens: tailTokens(req, resp.Keep),
	})
	_ = store.AppendLink(chain, relay.Link{SessionID: req.SessionID, Fingerprint: req.Fingerprint, Turn: req.Turn})
	sum, _ := store.ReadSummary(req.SessionID)
	sum.Relays++
	sum.Before, sum.After, sum.Floor, sum.Trigger = req.Reading.Tokens, 0, req.Reading.Floor, req.Trigger
	_ = store.WriteSummary(req.SessionID, sum)
}

const reasonPaused = "paused" // aval relay pause in this repository

// errRelayNoRuntime: enable found no supported runtime on this machine.
var errRelayNoRuntime = errors.New("relay: no supported runtime is installed")

// errRelayModMissing: enable found no installed relay mod.
var errRelayModMissing = errors.New("relay: the relay mod is not installed")

// errRelayWindowTooSmall: the hard threshold gives a compaction window under
// Claude Code's 100,000-token minimum.
var errRelayWindowTooSmall = errors.New("relay: the compaction window is under Claude Code's minimum")

// relayBrakes is the default brakes with the limits the environment sets
// (D3: env only). A value that is not a positive integer keeps the default.
func relayBrakes(getenv func(string) string) relay.Brakes {
	b := relay.DefaultBrakes()
	if n, err := strconv.Atoi(getenv("AVAL_RELAY_MAX_CHAIN")); err == nil && n > 0 {
		b.MaxChain = n
	}
	return b
}
