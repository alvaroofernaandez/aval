package guard

import "regexp"

// --- environment dumps ---------------------------------------------------

var (
	varRef = regexp.MustCompile(`\$\{?([A-Za-z_][A-Za-z0-9_]*)`)
	// plainVars are the variables an echo may print: where the shell is, not
	// what it holds.
	plainVars = set("HOME", "PWD", "OLDPWD", "USER", "LOGNAME", "SHELL", "TERM", "LANG", "TMPDIR", "HOSTNAME", "PATH", "EDITOR")
)

// dumpsEnv reports the commands that print the environment: printenv, a bare
// `set`, and echo or printf of a variable that is not a plain one. The word
// tokenizer drops quote marks, so '$TOKEN' in single quotes is denied too.
func dumpsEnv(name string, args []string) bool {
	switch name {
	case "printenv":
		return true
	case "set":
		return len(args) == 0
	case "echo", "printf":
		for _, a := range args {
			for _, m := range varRef.FindAllStringSubmatch(a, -1) {
				if !plainVars[m[1]] {
					return true
				}
			}
		}
	}
	return false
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
