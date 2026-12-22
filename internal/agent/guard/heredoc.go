package guard

import (
	"path"
	"slices"
	"strings"
)

// textReaders treat what they are given as data and run none of it as shell.
// A command missing here costs a false alarm, never a missed one.
var textReaders = set("cat", "tee", "head", "tail", "wc", "sort", "uniq", "cut", "tr", "grep", "egrep", "fgrep", "rg", "sed", "awk",
	"diff", "cmp", "patch", "base64", "shasum", "sha256sum", "md5", "less", "bat", "column", "fold", "nl", "tac", "rev", "pbcopy",
	"echo", "printf", "true", ":", "test", "[", "jq", "yq", "node", "bun", "deno", "ruby", "perl", "sqlite3", "git", "gh", "glab", "curl")

func readsText(name string) bool {
	return textReaders[name] || sqlTools[name] || pythons.MatchString(name)
}

// runsText are the commands that run their arguments or a file as shell.
func runsText(name string) bool {
	return shells[name] || name == "eval" || name == "source" || name == "."
}

// scriptOnStdin reports whether the stdin of cs[i] is analysed as a script:
// when a shell runs it, or when its heredoc has a quoted delimiter and
// something the guard does not know as a reader receives it.
func scriptOnStdin(cs []command, i int) bool {
	if cs[i].Stdin == "" {
		return false
	}
	known, files := true, []string{}
	for j, asArg := i, false; j >= 0; {
		words, _ := peel(cs[j].Words)
		if len(words) == 0 { // X=$(cat <<E ...): the text waits in a variable
			return slices.ContainsFunc(cs, evaluates)
		}
		name := base(words[0])
		switch {
		case asArg && (runsText(name) || strings.HasPrefix(words[0], "$(") || words[0][0] == '`'):
			return true
		case !asArg && runsStdin(words):
			return true
		}
		known = known && readsText(name)
		files = append(files, writes(cs[j], name, words[1:])...)
		if cs[j].PipeNext {
			j, asArg = j+1, false
		} else {
			j, asArg = cs[j].Host-1, true
		}
	}
	return cs[i].Literal && !known || slices.ContainsFunc(cs, func(c command) bool { return runsFile(c, files) })
}

func evaluates(c command) bool {
	words, _ := peel(c.Words)
	return len(words) > 0 && runsText(base(words[0]))
}

// runsStdin: a shell with no script of its own, or source /dev/stdin.
func runsStdin(words []string) bool {
	name, args := base(words[0]), words[1:]
	if !runsText(name) || name == "eval" {
		return false
	}
	if slices.Contains(args, "/dev/stdin") || shells[name] && slices.Contains(args, "-s") {
		return true
	}
	if _, inline := inlineScript(words, false); inline || !shells[name] {
		return false
	}
	return len(positionals(args, set("-o", "+o"))) == 0
}

// writes are the files a command writes: its > targets and tee's arguments.
func writes(c command, name string, args []string) (files []string) {
	for _, r := range c.Redirs {
		if r.Op == ">" {
			files = append(files, r.Target)
		}
	}
	if name == "tee" {
		files = append(files, positionals(args, nil)...)
	}
	return files
}

// runsFile compares base names: a cd in between changes the directory.
func runsFile(c command, files []string) bool {
	words, _ := peel(c.Words)
	if len(words) == 0 {
		return false
	}
	ran := words[:1]
	if runsText(base(words[0])) || slices.ContainsFunc(words, func(w string) bool { return shells[base(w)] }) {
		ran = words // bash x.sh, docker run ... bash /x.sh
	}
	for _, r := range c.Redirs {
		if r.Op == "<" && shells[base(words[0])] {
			ran = append(slices.Clone(ran), r.Target)
		}
	}
	return slices.ContainsFunc(files, func(f string) bool {
		return slices.ContainsFunc(ran, func(w string) bool { return path.Base(w) == path.Base(f) })
	})
}
