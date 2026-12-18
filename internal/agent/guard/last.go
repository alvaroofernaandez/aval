package guard

import (
	"path/filepath"
	"regexp"
	"strings"
)

// Denied is the last command the guard denied, as `aval guard allow --last`
// reads it back.
type Denied struct {
	Rule    string
	Command string
	// Exact is false when Command is redacted or cut: it can no longer be
	// allowed as it was run.
	Exact bool
	// Agent is the runtime that ran the hook (claude, opencode); Cwd its
	// directory. Both are empty when unknown.
	Agent, Cwd string
}

// maxRecorded caps the stored command; a longer one is cut and so not Exact.
const maxRecorded = 2000

// LastDenyPath is the private file holding the last denied command.
func LastDenyPath(getenv func(string) string, home string) string {
	return filepath.Join(filepath.Dir(AllowPath(getenv, home)), "guard.last-deny")
}

// recordDeny keeps the rule and the normalised command of a deny in one small
// private file, replaced on each deny. It runs on the deny path only. A word
// that may hold a secret is replaced first, because a denied command is
// whatever the agent wrote, `curl -H "Authorization: Bearer ..."` included.
// Failing to write is never an error: the hook's answer does not depend on it.
func recordDeny(o RunOptions, rule, cmd, agent, cwd string) {
	if o.WriteFile == nil {
		return
	}
	c, exact := redact(normalize(cmd))
	if len([]rune(c)) > maxRecorded {
		c, exact = string([]rune(c)[:maxRecorded]), false
	}
	flag := "exact"
	if !exact {
		flag = "redacted"
	}
	rec := rule + "\t" + flag + "\t" + c + "\n"
	if strings.ContainsAny(agent+cwd, "\t\n\r") {
		agent, cwd = "", ""
	}
	if agent+cwd != "" { // a second line, so a record without it still parses
		rec += agent + "\t" + cwd + "\n"
	}
	_ = o.WriteFile(LastDenyPath(o.Getenv, o.Home), []byte(rec))
}

// ParseDenied reads what recordDeny wrote.
func ParseDenied(s string) (Denied, bool) {
	first, second, _ := strings.Cut(strings.TrimSuffix(s, "\n"), "\n")
	f := strings.SplitN(first, "\t", 3)
	if len(f) != 3 || f[0] == "" || (f[1] != "exact" && f[1] != "redacted") {
		return Denied{}, false
	}
	d := Denied{Rule: f[0], Command: f[2], Exact: f[1] == "exact"}
	d.Agent, d.Cwd, _ = strings.Cut(second, "\t")
	return d, true
}

var (
	// secretName is a variable, flag or header name that holds a secret.
	secretName = regexp.MustCompile(`(?i)(token|secret|passw|pwd|api[-_]?key|auth|credential|cookie|private[-_]?key)`)
	userinfo   = regexp.MustCompile(`(://[^/\s:@]*:)[^/\s@]+@`)
	// tokenLike is a long run of token characters with a digit and a letter, or a well-known prefix.
	tokenLike   = regexp.MustCompile(`^[A-Za-z0-9_\-.+/=]{20,}$`)
	tokenPrefix = regexp.MustCompile(`^(sk-|ghp_|gho_|ghs_|github_pat_|xox[abp]-|AKIA|AIza|eyJ)`)
	hasDigit    = regexp.MustCompile(`[0-9]`)
	hasLetter   = regexp.MustCompile(`[A-Za-z]`)
)

const redacted = "***"

// redact replaces what may be a secret in a normalised command and reports
// whether nothing was replaced. It errs on the side of replacing.
func redact(cmd string) (string, bool) {
	words := strings.Split(cmd, " ")
	exact := true
	for i, w := range words {
		prev := ""
		if i > 0 {
			prev = strings.ToLower(strings.Trim(words[i-1], `"'`))
		}
		out := redactWord(w, prev)
		if out != w {
			words[i], exact = out, false
		}
	}
	return strings.Join(words, " "), exact
}

func redactWord(w, prev string) string {
	if u := userinfo.ReplaceAllString(w, "${1}"+redacted+"@"); u != w {
		return u
	}
	if k, _, ok := strings.Cut(w, "="); ok && secretName.MatchString(k) {
		return k + "=" + redacted
	}
	if prev == "bearer" || prev == "basic" || (strings.HasSuffix(prev, ":") && secretName.MatchString(prev)) {
		return redacted
	}
	bare := strings.Trim(w, `"'`)
	if i := strings.LastIndex(bare, "="); i >= 0 {
		bare = bare[i+1:]
	}
	if tokenPrefix.MatchString(bare) ||
		(tokenLike.MatchString(bare) && hasDigit.MatchString(bare) && hasLetter.MatchString(bare) && !strings.ContainsAny(bare[:1], "/.~")) {
		return strings.Replace(w, bare, redacted, 1)
	}
	return w
}
