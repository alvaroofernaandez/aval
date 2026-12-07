package secrets

import (
	"errors"
	"os"
	"slices"
	"strings"
)

// shellSyntax holds the characters that make a command more than one argv:
// operators, redirections, expansions and line breaks. A command holding any
// of them is never wrapped, because aval secrets exec runs argv, not a shell.
const shellSyntax = ";&|$`<>\n\r"

// runPrefix returns the command prefix of a `run <prefix>` line. A line such as
// `run=NAME` or `run = NAME` stays an old VAR=NAME line.
func runPrefix(line string) (string, bool) {
	if line != "run" && !strings.HasPrefix(line, "run ") && !strings.HasPrefix(line, "run\t") {
		return "", false
	}
	p := strings.TrimSpace(line[len("run"):])
	if strings.HasPrefix(p, "=") {
		return "", false
	}
	return p, true
}

// ParseRuns returns the declared command prefixes of a manifest. Any invalid
// line, a run line or an entry, makes the whole manifest invalid.
func ParseRuns(s string) ([]string, error) {
	_, runs, err := parseManifest(s)
	return runs, err
}

// LoadRuns reads the declared command prefixes of root's manifest; a missing
// file declares none.
func LoadRuns(root string) ([]string, error) {
	b, err := os.ReadFile(ManifestPath(root))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseRuns(string(b))
}

// Wrap returns cmd prefixed with `aval secrets exec --` when its leading words
// are one of the declared prefixes, compared word by word. A command with shell
// syntax, or one already run by aval secrets exec, is never wrapped.
func Wrap(cmd string, runs []string) (string, bool) {
	cmd = strings.TrimSpace(cmd)
	if strings.ContainsAny(cmd, shellSyntax) {
		return "", false
	}
	words := strings.Fields(cmd)
	if len(words) >= 3 && words[0] == "aval" && words[1] == "secrets" && words[2] == "exec" {
		return "", false
	}
	for _, r := range runs {
		p := strings.Fields(r)
		if len(p) > 0 && len(p) <= len(words) && slices.Equal(p, words[:len(p)]) {
			return "aval secrets exec -- " + cmd, true
		}
	}
	return "", false
}
