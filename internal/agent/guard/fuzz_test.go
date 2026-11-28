package guard

import (
	"strings"
	"testing"
	"time"
)

// fuzzBudget is how long one input may take: the guard is a hook on every Bash
// call, so a slow input stalls the session.
const fuzzBudget = 50 * time.Millisecond

// wrappers return the same command written another way. A denied command must
// stay denied under every one of them.
func wrappers(cmd string) map[string]string {
	w := map[string]string{
		"sh -c":    "sh -c '" + strings.ReplaceAll(cmd, "'", `'\''`) + "'",
		"variable": "AVAL_FUZZ=1 " + cmd,
		"env":      "env AVAL_FUZZ=1 " + cmd,
	}
	// Extra blanks cannot change a word unless something quotes or escapes.
	if !strings.ContainsAny(cmd, "'\"\\`$\n\t") {
		w["spaced"] = strings.ReplaceAll(cmd, " ", "   ")
	}
	return w
}

// fastestOfTwo is the time of the faster of up to two runs of Check over cmd.
func fastestOfTwo(cmd string) time.Duration {
	best := time.Hour
	for range 2 {
		start := time.Now()
		Check(cmd, ctx)
		best = min(best, time.Since(start))
		if best <= fuzzBudget {
			break
		}
	}
	return best
}

// FuzzGuardCommand pins three invariants of the command analysis: it never
// panics, it answers in under 50 ms, and a command it denies is still denied
// when wrapped in sh -c, prefixed with a variable or env, or re-spaced.
func FuzzGuardCommand(f *testing.F) {
	for _, c := range corpus() {
		f.Add(c)
	}
	for _, c := range []string{
		"", " ", "rm -rf", "rm -rf $HOME", "rm -rf ${HOME}/", "sh -c", "sh -c 'rm -rf /'", `bash -c "git push -f origin main"`,
		"xargs rm -rf < list", "echo 'unterminated", "$(rm -rf /)", "`rm -rf ~`", "a;b|c&&d||e", "eval \"$X\"",
	} {
		f.Add(c)
	}
	f.Fuzz(func(t *testing.T, cmd string) {
		_, denied := Check(cmd, ctx)
		// A pause by the fuzzing workers (GC, a busy core) is not the input's
		// fault: only an input that is slow twice in a row is a finding.
		if d := fastestOfTwo(cmd); d > fuzzBudget {
			t.Fatalf("%q took %s, over %s", cmd, d, fuzzBudget)
		}
		if !denied {
			return
		}
		for name, wrapped := range wrappers(cmd) {
			if _, still := Check(wrapped, ctx); !still {
				t.Errorf("%q is denied but %s makes it pass: %q", cmd, name, wrapped)
			}
		}
	})
}
