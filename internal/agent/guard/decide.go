package guard

import (
	"strings"
)

// Options carries what a decision needs from outside. ReadAllow is called only
// after a rule has matched, so a command that breaks no rule costs no read.
type Options struct {
	Ctx       Context
	ReadAllow func() ([]string, error)
	// Note is appended to a deny or ask reason, e.g. to say a policy was ignored.
	Note func() string
}

// Decision is the outcome for one Bash command. Deny and Ask are exclusive;
// neither set means the command passes.
type Decision struct {
	Deny, Ask    bool
	Rule, Reason string
}

const allowFile = "~/.config/aval/private/guard.allow"

var ruleText = map[string]string{
	ruleRm:          "rm -rf outside the project and home, or on /, ~ or the home folder",
	rulePush:        "a forced push to main or master",
	ruleSQL:         "DROP DATABASE or TRUNCATE against a host that is not local",
	ruleDocker:      "docker volume or system prune",
	ruleKubectl:     "kubectl delete",
	rulePipe:        "a download piped into a shell",
	ruleSecret:      "reading SSH keys, AWS credentials, an .env file or a keychain value",
	ruleEnv:         "printing the environment: printenv, env, set, or echo of a variable",
	ruleSecretsPush: "sending a secret file or value to a remote service",
	ruleSecretsProd: "running a command with the prod secrets: aval secrets exec --env prod",
	ruleHeavy:       "a full test suite, a build or a Gradle task outside the machine's queue",
	ruleGuard:       "changing the guard policy or allow-list with aval guard protect, level, allow or preset",
}

const maxShown = 200

// Decide runs the rules over cmd. A command that breaks one is denied unless
// the allow-list names that exact command. A panic is an internal error and
// lets the command through; an allow-list that cannot be read leaves a
// matched command denied.
func Decide(cmd string, o Options) (d Decision) {
	defer func() {
		if recover() != nil {
			d = Decision{}
		}
	}()
	f, hit := Check(cmd, o.Ctx)
	if !hit {
		return Decision{}
	}
	if o.ReadAllow != nil {
		entries, err := o.ReadAllow()
		if err == nil && allowed(cmd, entries) {
			return Decision{}
		}
	}
	note := ""
	if o.Note != nil {
		note = o.Note()
	}
	if o.Ctx.Level != nil && o.Ctx.Level(f.Rule) == LevelAsk {
		// A deny elsewhere in the same command outranks an ask.
		strict := o.Ctx
		strict.Level = func(r string) string {
			if o.Ctx.Level(r) == LevelDeny {
				return LevelDeny
			}
			return LevelAllow
		}
		if g, ok := Check(cmd, strict); ok {
			return Decision{Deny: true, Rule: g.Rule, Reason: reason(g.Rule, cmd) + note}
		}
		return Decision{Ask: true, Rule: f.Rule, Reason: askReason(f.Rule, cmd) + note}
	}
	return Decision{Deny: true, Rule: f.Rule, Reason: reason(f.Rule, cmd) + note}
}

func shown(cmd string) string {
	r := []rune(strings.Join(strings.Fields(cmd), " "))
	if len(r) > maxShown {
		return string(r[:maxShown]) + "..."
	}
	return string(r)
}

func askReason(rule, cmd string) string {
	return "aval guard asks before this command (" + rule + ": " + ruleText[rule] + "). Command: " + shown(cmd) + "."
}

func reason(rule, cmd string) string {
	text := shown(cmd)
	if rule == ruleHeavy {
		return "aval guard blocked this command (" + rule + ": " + ruleText[rule] + "). Command: " + text +
			". Several agents share this machine's memory: run it as `aval heavy run -- <command>`, which waits for its turn." +
			" It can take a while, so start it in the background. One test file on its own needs no queue."
	}
	return "aval guard blocked this command (" + rule + ": " + ruleText[rule] + "). Command: " + text +
		". If you really mean it, add the full command as one line to " + allowFile + " (a private file, never committed)."
}

func normalize(s string) string { return strings.Join(strings.Fields(s), " ") }

func allowed(cmd string, entries []string) bool {
	n := normalize(cmd)
	for _, e := range entries {
		if e == n {
			return true
		}
	}
	return false
}

// parseAllow reads guard.allow: one full command per line, blank lines and
// lines starting with # ignored. Whitespace is normalised, so an entry matches
// the whole command and never a prefix of it.
func parseAllow(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		l = normalize(l)
		if l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}
