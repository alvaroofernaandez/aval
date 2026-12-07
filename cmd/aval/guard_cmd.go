package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/agent/guard"
	"github.com/alvaroofernaandez/aval/internal/i18n"
	"github.com/charmbracelet/x/term"
)

// errGuardNeedsTTY is a policy write attempted without a terminal on stdin:
// the policy is the user's to write, so an agent's shell never can.
var errGuardNeedsTTY = errors.New("guard: changing the policy needs an interactive terminal")

// guardDeps is the machine `aval guard` writes on.
type guardDeps struct {
	// isTTY reports whether stdin is an interactive terminal; nil is the real one.
	isTTY func() bool
}

func (d guardDeps) tty() bool {
	if d.isTTY != nil {
		return d.isTTY()
	}
	return term.IsTerminal(os.Stdin.Fd())
}

// runGuardPolicy is runGuardCmd on the real terminal.
func runGuardPolicy(args []string, flags uiFlags, c cmdIO) error {
	return runGuardCmd(args, flags, c, guardDeps{})
}

// runGuardCmd runs `aval guard list | protect PATH | level RULE LEVEL | allow COMMAND`.
// The three writes edit the private files atomically and only from a terminal.
func runGuardCmd(args []string, flags uiFlags, c cmdIO, d guardDeps) error {
	ui, err := langOnlySettings(flags, c.env)
	if err != nil {
		return err
	}
	tr := i18n.New(ui.Lang)
	home, _ := userHomeDir(c.env)
	policy, allow := guard.PolicyPath(c.env, home), guard.AllowPath(c.env, home)

	if len(args) == 1 && args[0] == "list" {
		return guardList(c, tr, home, policy, allow)
	}
	var file string
	var edit func(text string) (string, error)
	var done string
	switch {
	case len(args) == 3 && args[0] == "level":
		file, done = policy, tr.T("cli.guard.level.set", i18n.Args{"rule": args[1], "level": args[2], "file": policy})
		edit = func(t string) (string, error) { return guard.SetLevel(t, args[1], args[2]) }
	case len(args) == 2 && args[0] == "protect":
		file, done = policy, tr.T("cli.guard.protect.added", i18n.Args{"path": args[1], "file": policy})
		edit = func(t string) (string, error) { return guard.AddProtect(t, args[1], home) }
	case len(args) >= 2 && args[0] == "allow":
		cmd := strings.Join(args[1:], " ")
		file, done = allow, tr.T("cli.guard.allow.added", i18n.Args{"command": cmd, "file": allow})
		edit = func(t string) (string, error) { return guard.AddAllow(t, cmd) }
	default:
		return newUsage(tr.T("cli.guard.usage", nil))
	}
	if !d.tty() {
		return localizedError{err: errGuardNeedsTTY, text: tr.T("cli.guard.needs_tty", nil)}
	}
	if err := guardWrite(file, edit, tr); err != nil {
		return err
	}
	_, err = fmt.Fprintln(c.stdout, done)
	return err
}

// guardWrite reads file, applies edit and replaces it atomically.
func guardWrite(file string, edit func(string) (string, error), tr i18n.Translator) error {
	old, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	text, err := edit(string(old))
	if errors.Is(err, guard.ErrPolicy) {
		return localizedError{err: err, text: tr.T("cli.guard.invalid", i18n.Args{"detail": err.Error()})}
	}
	if err != nil {
		return err
	}
	return writeAtomic(file, []byte(text))
}

func guardList(c cmdIO, tr i18n.Translator, home, policy, allow string) error {
	text := readOrEmpty(policy)
	p, err := guard.ParsePolicy(text, home, "")
	if err != nil {
		fmt.Fprintln(c.stdout, tr.T("cli.guard.list.invalid", i18n.Args{"file": policy}))
		p = guard.Policy{}
	}
	fmt.Fprintln(c.stdout, tr.T("cli.guard.list.levels", i18n.Args{"file": policy}))
	for _, r := range guard.Rules() {
		lv := p.Levels[r]
		if lv == "" {
			lv = guard.LevelDeny
		}
		fmt.Fprintf(c.stdout, "  %-18s %s\n", r, lv)
	}
	fmt.Fprintln(c.stdout, tr.T("cli.guard.list.protected", nil))
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if f := strings.Fields(l); len(f) == 2 && f[0] == "protect" && err == nil {
			fmt.Fprintf(c.stdout, "  %s\n", f[1])
			n++
		}
	}
	if n == 0 {
		fmt.Fprintln(c.stdout, "  "+tr.T("cli.guard.list.none", nil))
	}
	fmt.Fprintln(c.stdout, tr.T("cli.guard.list.allow", i18n.Args{"file": allow}))
	n = 0
	for _, l := range strings.Split(readOrEmpty(allow), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			fmt.Fprintf(c.stdout, "  %s\n", l)
			n++
		}
	}
	if n == 0 {
		fmt.Fprintln(c.stdout, "  "+tr.T("cli.guard.list.none", nil))
	}
	return nil
}

func readOrEmpty(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// writeAtomic replaces path through a temp file in the same folder, so the
// hook never reads a half-written policy.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".guard-*.tmp")
	if err != nil {
		return err
	}
	name := f.Name()
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, 0o600)
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}
