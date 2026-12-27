package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/contextport"
	"github.com/alvaroofernaandez/aval/internal/agent/donegate"
	"github.com/alvaroofernaandez/aval/internal/agent/fmthook"
	"github.com/alvaroofernaandez/aval/internal/agent/guard"
	"github.com/alvaroofernaandez/aval/internal/agent/hookprofile"
	"github.com/alvaroofernaandez/aval/internal/agent/lessons"
	"github.com/alvaroofernaandez/aval/internal/agent/notes"
	"github.com/alvaroofernaandez/aval/internal/agent/rateguard"
	"github.com/alvaroofernaandez/aval/internal/agent/repoprofile"
	"github.com/alvaroofernaandez/aval/internal/agent/rtkhook"
	"github.com/alvaroofernaandez/aval/internal/appdirs"
	"github.com/alvaroofernaandez/aval/internal/core/doctor"
	"github.com/alvaroofernaandez/aval/internal/core/secrets"
	"github.com/alvaroofernaandez/aval/internal/deck"
	"github.com/alvaroofernaandez/aval/internal/devops/heavy"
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
		repoProfileHook(in, out, getenv) // SessionStart; never fails the session
	case "plan-gate":
		gateHook(in, out, getenv, home)
	case "rate-guard":
		// PreToolUse on Bash, sync: fails open, exits 0 whatever happens.
		rateguard.Run(in, out, func() ([]string, error) { return rateGuardHosts(getenv) })
	case "guard":
		runGuard(in, out, getenv)
	case "rtk-rewrite":
		// One hook owns updatedInput for Bash: the secrets wrap first, else rtk.
		rtkhook.Run(in, out, c.stderr, contextport.Select(contextport.ExecRunner()), wrapDeclared)
	case "secrets-wrap":
		// The wrap alone, never rtk; register this or rtk-rewrite, not both (ADR 0013).
		rtkhook.Run(in, out, c.stderr, nil, wrapDeclared)
	case "pre-push":
		return runPrePush(args[1:], in, out, c.stderr, getenv)
	case "fmt":
		// PostToolUse, sync: formats the edited file; a failure is one line on
		// stderr and never fails the edit.
		fmthook.Run(in, c.stderr, fmthook.DefaultOptions())
	case "relay-precompact", "relay-sessionstart", "relay-prompt", "relay-sessionend":
		relayHook(name, c)
	case "relay":
		relayDialect(args[1:], c)
	case "done-gate":
		doneGate(args[1:], c)
	case "lessons":
		// Exit 0 whatever happens: a lessons hook that can fail is a hook that
		// can be mistaken for a block.
		_ = lessons.Run(in, out, lessonsOptions(getenv))
	default:
		return newUsage("usage: aval hook " + strings.Join(hookNames, "|") + " (reads hook JSON on stdin)")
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

// gateHook runs the plan gate: PreToolUse, sync, fail open, exit 0 whatever
// happens.
func gateHook(in io.Reader, out io.Writer, getenv func(string) string, home func() (string, error)) {
	cache, err := deck.PlanCacheDirFrom(getenv, home)
	if err != nil {
		return
	}
	deck.Gate(in, out, deck.GateOptions{Off: getenv("AVAL_PLAN_DECK_OFF") != "", Now: time.Now(), Cache: cache})
}

// runGuard is PreToolUse on Bash, sync: fails open, exits 0 whatever happens.
// The allow-list is read only after a rule matched (ADR 0009).
func runGuard(in io.Reader, out io.Writer, getenv func(string) string) {
	home, _ := userHomeDir(getenv)
	guard.Run(in, out, guard.RunOptions{Home: home, HeavyAgent: heavy.AgentPath(home), Getenv: getenv, ReadFile: os.ReadFile, Exists: exists, WriteFile: writePrivate})
}

// writePrivate replaces a private file, creating its folder: the guard's
// last-deny record, written only when a command was denied.
func writePrivate(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func lessonsOptions(getenv func(string) string) lessons.Options {
	home, _ := userHomeDir(getenv)
	dir := getenv("AVAL_LESSONS_DIR")
	if dir == "" && home != "" {
		dir = filepath.Join(home, ".claude", "lessons")
	}
	state := ""
	if base := (appdirs.Env{Getenv: getenv, Home: home, GOOS: runtime.GOOS}).State(); home != "" || getenv("XDG_STATE_HOME") != "" {
		state = filepath.Join(base, "aval", "lessons")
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
// repoProfileHook adds the repo's live notes to the profile: one read and a
// stat per evidence path, nothing written.
func repoProfileHook(in io.Reader, out io.Writer, getenv func(string) string) {
	raw, _ := io.ReadAll(io.LimitReader(in, 1<<20))
	var p struct {
		Cwd string `json:"cwd"`
	}
	_ = json.Unmarshal(raw, &p)
	lines := profileNotes(getenv)
	if p.Cwd != "" {
		ns, exists := readNotes(repoRootOr(p.Cwd))
		for l := range strings.Lines(notes.Render(notes.Prune(ns, time.Now(), exists))) {
			lines = append(lines, "note "+strings.TrimSuffix(l, "\n"))
		}
	}
	repoprofile.Run(bytes.NewReader(raw), out, lines...)
}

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
	cache, err := deck.PlanCacheDirFrom(c.env, home) // XDG_CACHE_HOME, else ~/.cache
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

// splitFlags separates positionals from flags. valued flags take the next
// argument; the rest are booleans. Flags may appear anywhere.
func splitFlags(args []string, valued ...string) (pos []string, flags map[string][]string) {
	flags = map[string][]string{}
	isValued := map[string]bool{}
	for _, v := range valued {
		isValued[v] = true
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case isValued[a] && i+1 < len(args):
			flags[a] = append(flags[a], args[i+1])
			i++
		case strings.HasPrefix(a, "--"):
			flags[a] = append(flags[a], "")
		default:
			pos = append(pos, a)
		}
	}
	return pos, flags
}

// wrapDeclared runs a command the project's secrets manifest declares under
// `aval secrets exec --` (ADR 0013). The repository is found with stats only;
// a missing, unreadable or invalid manifest wraps nothing.
func wrapDeclared(cwd, cmd string) (string, bool) {
	if cwd == "" {
		return "", false
	}
	runs, err := secrets.LoadRuns(secrets.ProjectRoot(cwd))
	if err != nil {
		return "", false
	}
	return secrets.Wrap(cmd, runs)
}
