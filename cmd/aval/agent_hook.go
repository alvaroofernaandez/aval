package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/donegate"
	"github.com/alvaroofernaandez/aval/internal/agent/fmthook"
	"github.com/alvaroofernaandez/aval/internal/agent/guard"
	"github.com/alvaroofernaandez/aval/internal/agent/hookprofile"
	"github.com/alvaroofernaandez/aval/internal/agent/lessons"
	"github.com/alvaroofernaandez/aval/internal/agent/rateguard"
	"github.com/alvaroofernaandez/aval/internal/agent/repoprofile"
	"github.com/alvaroofernaandez/aval/internal/agent/rtkhook"
	"github.com/alvaroofernaandez/aval/internal/core/doctor"
	"github.com/alvaroofernaandez/aval/internal/deck"
	"github.com/alvaroofernaandez/aval/internal/design/ack"
	"github.com/alvaroofernaandez/aval/internal/design/hook"
)

// runHook is `aval hook <name>`: agent-hook entry points that must be fast and
// must never fail the tool call that triggered them. They run before the repo
// or the update check are even looked at, so they need no install.manifest.
func runHook(args []string, c cmdIO) error {
	in, out, getenv := c.stdin, c.stdout, c.env
	home := func() (string, error) { return userHomeDir(getenv) }
	name := ""
	if len(args) > 0 {
		name = args[0]
	}
	if !hookAllowed(name, c) {
		return nil
	}
	switch name {
	case "repo-profile":
		repoprofile.Run(in, out, profileNotes(getenv)...) // SessionStart; never fails the session
	case "design-gate", "plan-gate", "design-shot-stop":
		gateHook(name, in, out, getenv, home)
	case "rate-guard":
		// PreToolUse on Bash, sync: fails open, exits 0 whatever happens.
		rateguard.Run(in, out, func() ([]string, error) { return rateGuardHosts(getenv) })
	case "guard":
		runGuard(in, out, getenv)
	case "rtk-rewrite":
		rtkhook.Run(in, out, c.stderr, rtkhook.Lookup())
	case "pre-push":
		return runPrePush(args[1:], in, out, c.stderr, getenv)
	case "fmt":
		// PostToolUse, sync: formats the edited file; a failure is one line on
		// stderr and never fails the edit.
		fmthook.Run(in, c.stderr, fmthook.DefaultOptions())
	case "relay-precompact", "relay-sessionstart", "relay-prompt", "relay-sessionend":
		relayHook(name, c)
	case "done-gate":
		doneGate(args[1:], c)
	case "lessons":
		// Exit 0 whatever happens: a lessons hook that can fail is a hook that
		// can be mistaken for a block.
		_ = lessons.Run(in, out, lessonsOptions(getenv))
	default:
		return newUsage("usage: aval hook lessons|repo-profile|relay-precompact|relay-sessionstart|relay-prompt|relay-sessionend|design-gate|plan-gate|design-shot-stop|rate-guard|guard|rtk-rewrite|pre-push|fmt|done-gate (reads hook JSON on stdin)")
	}
	return nil
}

// hookAllowed applies AVAL_HOOK_PROFILE: a hook the profile turns off exits 0
// with one line on stderr, never silently. An unknown value warns once and
// runs as strict.
func hookAllowed(name string, c cmdIO) bool {
	p, warn := hookprofile.Active(c.env)
	if warn != "" {
		fmt.Fprintln(c.stderr, "aval hook "+name+": "+warn)
	}
	if hookprofile.Enabled(name, p) {
		return true
	}
	fmt.Fprintln(c.stderr, hookprofile.OffLine(name, p))
	return false
}

// gateHook runs the design and plan gates: PreToolUse (and Stop for the shot
// check), sync, fail open, exit 0 whatever happens.
func gateHook(name string, in io.Reader, out io.Writer, getenv func(string) string, home func() (string, error)) {
	switch name {
	case "design-gate":
		cache, err := ack.CacheDirFrom(getenv, home)
		if err != nil {
			return
		}
		hook.Gate(in, out, hook.GateOptions{
			Off: getenv("DESIGN_PIPELINE_OFF") != "", Cache: cache, TTL: ack.TTLFrom(getenv), Now: time.Now(),
		})
	case "plan-gate":
		cache, err := deck.PlanCacheDirFrom(getenv, home)
		if err != nil {
			return
		}
		deck.Gate(in, out, deck.GateOptions{Off: getenv("AVAL_PLAN_DECK_OFF") != "", Now: time.Now(), Cache: cache})
	case "design-shot-stop":
		cache, err := ack.CacheDirFrom(getenv, home)
		if err != nil {
			return
		}
		hook.ShotStop(in, out, hook.StopOptions{Off: getenv("DESIGN_PIPELINE_OFF") != "", Cache: cache})
	}
}

// runGuard is PreToolUse on Bash, sync: fails open, exits 0 whatever happens.
// The allow-list is read only after a rule matched (ADR 0009).
func runGuard(in io.Reader, out io.Writer, getenv func(string) string) {
	home, _ := userHomeDir(getenv)
	guard.Run(in, out, guard.RunOptions{Home: home, Getenv: getenv, ReadFile: os.ReadFile})
}

func lessonsOptions(getenv func(string) string) lessons.Options {
	home, _ := userHomeDir(getenv)
	dir := getenv("AVAL_LESSONS_DIR")
	if dir == "" && home != "" {
		dir = filepath.Join(home, ".claude", "lessons")
	}
	state := getenv("XDG_STATE_HOME")
	if state == "" && home != "" {
		state = filepath.Join(home, ".local", "state")
	}
	if state != "" {
		state = filepath.Join(state, "aval", "lessons")
	}
	return lessons.Options{Dir: dir, StateDir: state}
}

// rateGuardHosts reads only the rate-guard hosts file and env, never the aval
// config: the hook runs before every Bash call.
func rateGuardHosts(getenv func(string) string) ([]string, error) {
	home, _ := userHomeDir(getenv)
	return rateguard.Hosts(getenv, os.ReadFile, runtime.GOOS, home)
}

// doctorHookProfile is what `aval doctor` shows about AVAL_HOOK_PROFILE.
func doctorHookProfile(getenv func(string) string) *doctor.HookProfile {
	p, warn := hookprofile.Active(getenv)
	return &doctor.HookProfile{Name: p.String(), Inactive: hookprofile.Inactive(p), Warning: warn}
}

// profileNotes is the SessionStart line that makes a degraded hook profile loud.
func profileNotes(getenv func(string) string) []string {
	p, warn := hookprofile.Active(getenv)
	var notes []string
	if warn != "" {
		notes = append(notes, warn)
	}
	if off := hookprofile.Inactive(p); len(off) > 0 {
		notes = append(notes, hookprofile.EnvVar+"="+p.String()+": hooks off: "+strings.Join(off, ", "))
	}
	return notes
}

// doneGate is `aval hook done-gate [mark]`: Stop runs the gate, UserPromptSubmit
// (`mark`) saves the turn-start state. Both exit 0 whatever happens.
func doneGate(args []string, c cmdIO) {
	home := func() (string, error) { return userHomeDir(c.env) }
	cache, err := ack.CacheDirFrom(c.env, home)
	if err != nil {
		return
	}
	opt := donegate.Options{Cache: cache}
	if n, err := strconv.Atoi(c.env("AVAL_DONE_GATE_BUDGET")); err == nil && n > 0 {
		opt.Budget = time.Duration(n) * time.Second
	}
	if len(args) > 0 && args[0] == "mark" {
		donegate.Mark(c.stdin, opt)
		return
	}
	donegate.Run(c.stdin, c.stdout, opt)
}
