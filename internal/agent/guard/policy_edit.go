package guard

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// The editors below take the text of a private file and return the new text,
// so the CLI owns the I/O (and the TTY check) and these stay pure.

// Rules lists the rule ids a policy can name, sorted.
func Rules() []string {
	out := make([]string, 0, len(ruleText))
	for r := range ruleText {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

func withNewline(s string) string {
	if s != "" && !strings.HasSuffix(s, "\n") {
		return s + "\n"
	}
	return s
}

// SetLevel sets the level of rule in the policy text: it rewrites the rule's
// `level` line or appends one. Comments and other lines are kept.
func SetLevel(text, rule, level string) (string, error) {
	if _, err := ParsePolicy("level "+rule+" "+level, "", ""); err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	line := "level " + rule + " " + level
	for i, l := range lines {
		if f := strings.Fields(l); len(f) == 3 && f[0] == "level" && f[1] == rule {
			lines[i] = line
			return strings.Join(lines, "\n") + "\n", nil
		}
	}
	return withNewline(text) + line + "\n", nil
}

// AddProtect appends `protect glob` unless it is already there. glob is
// checked as the global policy reads it (home expands `~`).
func AddProtect(text, glob, home string) (string, error) {
	if strings.ContainsAny(glob, " \t\r\n") {
		return "", fmt.Errorf("%w: a path has no whitespace", ErrPolicy)
	}
	line := "protect " + glob
	if _, err := ParsePolicy(line, home, ""); err != nil {
		return "", err
	}
	return appendLine(text, line), nil
}

// AddAllow appends one exact command to the allow-list text, whitespace
// normalised as the guard matches it, unless it is already there.
func AddAllow(text, cmd string) (string, error) {
	n := normalize(cmd)
	if n == "" || strings.HasPrefix(n, "#") || strings.ContainsAny(cmd, "\r\n") {
		return "", fmt.Errorf("%w: an allow entry is one command on one line", ErrPolicy)
	}
	if slices.Contains(parseAllow(text), n) {
		return text, nil
	}
	return withNewline(text) + n + "\n", nil
}

func appendLine(text, line string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) == line {
			return text
		}
	}
	return withNewline(text) + line + "\n"
}
