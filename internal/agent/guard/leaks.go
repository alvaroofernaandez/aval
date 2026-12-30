package guard

import (
	"regexp"
	"slices"
	"strings"
)

// --- environment dumps ---------------------------------------------------

var (
	varRef = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)`)
	// plainVars are the variables an echo may print: where the shell is, not
	// what it holds.
	plainVars = set("HOME", "PWD", "OLDPWD", "USER", "LOGNAME", "SHELL", "TERM", "LANG", "TMPDIR", "HOSTNAME", "PATH", "EDITOR",
		"PIPESTATUS", "pipestatus")
	// secretEnv adds to secretName the usual names of keys and of connection
	// strings, which carry a password.
	secretEnv  = regexp.MustCompile(`KEY|DSN$|_UR[LI]$`)
	assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\+?=`)
	// blockWords open a block and may come before an assignment.
	blockWords = set("if", "then", "else", "elif", "do", "while", "until", "!", "{")
	declares   = set("export", "local", "declare", "typeset", "readonly")
)

// dumpsEnv reports the commands that print the environment: printenv, a bare
// `set`, and echo or printf of a variable that is neither a plain one nor set
// by the command itself. The word tokenizer drops quote marks, so '$TOKEN' in
// single quotes is denied too. before are the commands that run earlier.
func dumpsEnv(name string, args []string, before []command) bool {
	switch name {
	case "printenv":
		return true
	case "set":
		return len(args) == 0
	case "echo", "printf":
		text := strings.Join(args, " ")
		return readsEnv(text, nil) && readsEnv(text, localVars(before))
	}
	return false
}

// readsEnv reports text that expands a variable neither plain nor in local.
func readsEnv(text string, local locals) bool {
	for _, m := range varRef.FindAllStringSubmatch(text, -1) {
		if !plainVars[m[1]] && !local[m[1]] {
			return true
		}
	}
	return false
}

// locals are the variables a script sets from something other than the
// environment. A later assignment from the environment makes the name false.
type locals map[string]bool

func localVars(cs []command) locals {
	l := locals{}
	for _, c := range cs {
		words := c.Words
		for len(words) > 0 && blockWords[words[0]] {
			words = words[1:]
		}
		if len(words) > 2 && words[0] == "for" && words[2] == "in" {
			l.mark(words[1], !readsEnv(strings.Join(words[3:], " "), l))
		} else if w, _ := peel(words); len(w) > 0 && w[0] == "read" {
			l.read(w[1:], c)
		} else {
			l.assign(words)
		}
	}
	return l
}

// mark records whether name holds the script's own value. A name that says
// secret never does: the assignment may sit in a branch that did not run.
func (l locals) mark(name string, own bool) {
	l[name] = own && !secretName.MatchString(name) && !secretEnv.MatchString(name)
}

func (l locals) read(names []string, c command) {
	from := c.Stdin
	for _, r := range c.Redirs {
		from += " " + r.Target
	}
	for _, name := range names {
		l.mark(name, !readsEnv(from, l))
	}
}

// assign marks the names in words when every word assigns: in `X=1 cmd` the
// value reaches only cmd.
func (l locals) assign(words []string) {
	if len(words) > 0 && declares[words[0]] {
		words = skipFlags(words[1:], nil)
	}
	if slices.ContainsFunc(words, func(w string) bool { return !assignment.MatchString(w) }) {
		return
	}
	for _, w := range words {
		name, value, _ := strings.Cut(w, "=")
		name, appends := strings.CutSuffix(name, "+")
		// X=(...) reads as an empty X= and another command: its value is unknown.
		l.mark(name, value != "" && !readsEnv(value, l) && (!appends || l[name]))
	}
}

// bareEnv reports `env` with no command to run, once peel has stripped it: env
// then prints the whole environment. words are the raw words before peel.
func bareEnv(words []string) bool {
	for _, w := range words {
		if base(w) == "env" {
			return true
		}
	}
	return false
}

// --- more readers of protected files -------------------------------------

var (
	pythons   = regexp.MustCompile(`^python[0-9.]*$`)
	stringLit = regexp.MustCompile(`["']([^"']+)["']`)
)

// scriptReadsSecret reports python -c or node -e whose inline code names a
// protected path in a string literal. A path built at run time is out of reach.
func scriptReadsSecret(name string, args []string, c Context) bool {
	inline := map[string]bool{"-c": pythons.MatchString(name), "-e": name == "node", "--eval": name == "node", "-p": name == "node"}
	for i, a := range args {
		if !inline[a] || i+1 >= len(args) {
			continue
		}
		for _, m := range stringLit.FindAllStringSubmatch(args[i+1], -1) {
			if secretPath(m[1], c) {
				return true
			}
		}
	}
	return false
}

// --- aval secrets --------------------------------------------------------

// printsAvalSecret reports `aval secrets get --show` and `aval secrets
// headers`: the keychain values, printed. exec stays open, it never prints.
// A global flag and its value may come first.
func printsAvalSecret(args []string) bool {
	for i := 0; i < len(args) && i < 3; i++ {
		if args[i] != "secrets" || i+1 >= len(args) {
			continue
		}
		switch args[i+1] {
		case "headers":
			return true
		case "get":
			for _, a := range args[i+2:] {
				if a == "--show" {
					return true
				}
			}
		}
		return false
	}
	return false
}
