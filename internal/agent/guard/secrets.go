package guard

import (
	"path"
	"regexp"
	"strings"
)

var (
	secretReaders = set("cat", "head", "tail", "less", "more", "bat", "batcat", "cp", "tac", "nl", "grep", "egrep", "fgrep", "rg",
		"awk", "gawk", "mawk", "sed", "xxd", "source", ".")
	envFile    = regexp.MustCompile(`^\.env(rc)?([.\-_].*)?$`)
	envExample = set(".env.example", ".env.sample", ".env.template", ".env.dist")
)

func secretPath(w string, c Context) bool {
	w = expand(w, c)
	b := path.Base(strings.ReplaceAll(w, `\`, "/"))
	if envFile.MatchString(b) && !envExample[b] {
		return true
	}
	p, ok := resolve(w, c)
	if !ok {
		return false
	}
	if c.Home != "" {
		home := clean(c.Home)
		if within(p, home+"/.ssh") || within(p, home+"/.aws") {
			return true
		}
	}
	return c.Protected != nil && c.Protected(p)
}

// readsKeychain reports a command that prints a stored password: macOS
// `security find-*-password` with -w or -g, `security -i` (its commands come
// from stdin, out of the guard's sight), and Linux `secret-tool lookup` or
// `search`.
func readsKeychain(name string, args []string) bool {
	switch name {
	case "secret-tool":
		return len(args) > 0 && (args[0] == "lookup" || args[0] == "search")
	case "security":
		i, interactive := getopt(args, "p", "i")
		if interactive {
			return true
		}
		if i >= len(args) || (args[i] != "find-generic-password" && args[i] != "find-internet-password") {
			return false
		}
		for rest := args[i+1:]; len(rest) > 0; rest = rest[1:] { // rest[0] after getopt: an operand, such as a keychain path
			n, hit := getopt(rest, "acCdDGjlprsPt", "gw")
			if hit {
				return true
			}
			if rest = rest[n:]; len(rest) == 0 {
				break
			}
		}
	}
	return false
}

// getopt walks the option clusters at the start of args as getopt(3) does: a
// letter in values takes the rest of its cluster, or the next argument, as its
// value. It returns the index of the first operand and whether a letter in want
// appeared.
func getopt(args []string, values, want string) (int, bool) {
	i := 0
	for ; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return i + 1, false
		}
		if len(a) < 2 || a[0] != '-' {
			return i, false
		}
		for k := 1; k < len(a); k++ {
			if strings.IndexByte(want, a[k]) >= 0 {
				return i, true
			}
			if strings.IndexByte(values, a[k]) >= 0 {
				if k == len(a)-1 {
					i++ // the value is the next argument
				}
				break
			}
		}
	}
	return i, false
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
