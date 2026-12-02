package guard

import (
	"path"
	"regexp"
	"strings"
)

var (
	secretReaders = set("cat", "head", "tail", "less", "more", "bat", "batcat", "cp", "tac", "nl", "grep", "egrep", "fgrep", "rg")
	envFile       = regexp.MustCompile(`^\.env(rc)?([.\-_].*)?$`)
	envExample    = set(".env.example", ".env.sample", ".env.template", ".env.dist")
)

func secretPath(w string, c Context) bool {
	w = expand(w, c)
	b := path.Base(strings.ReplaceAll(w, `\`, "/"))
	if envFile.MatchString(b) && !envExample[b] {
		return true
	}
	if c.Home == "" {
		return false
	}
	p, ok := resolve(w, c)
	if !ok {
		return false
	}
	home := clean(c.Home)
	return within(p, home+"/.ssh") || within(p, home+"/.aws")
}

// readsKeychain reports a command that prints a stored password: macOS
// `security find-*-password` with -w or -g (alone or combined, as in -gw), and
// Linux `secret-tool lookup` or `search`.
func readsKeychain(name string, args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch name {
	case "secret-tool":
		return args[0] == "lookup" || args[0] == "search"
	case "security":
		if args[0] != "find-generic-password" && args[0] != "find-internet-password" {
			return false
		}
		for _, a := range args[1:] {
			if len(a) > 1 && a[0] == '-' && strings.Trim(a[1:], "gw") == "" {
				return true
			}
		}
	}
	return false
}

func readsSecret(name string, args []string, c Context) bool {
	var files []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") || a == "-" {
			files = append(files, a)
		}
	}
	switch name {
	case "cp":
		if len(files) > 0 {
			files = files[:len(files)-1] // the destination is written, not read
		}
	case "grep", "egrep", "fgrep", "rg":
		if len(files) > 0 {
			files = files[1:] // the pattern
		}
	}
	for _, f := range files {
		if secretPath(f, c) {
			return true
		}
	}
	return false
}
