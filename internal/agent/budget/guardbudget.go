package budget

import (
	"regexp"
	"strings"
	"time"
)

// guardBudget is the ceiling of `aval hook guard`: it runs before every Bash
// call, so it gets half of the generic budget. `aval hook secrets-wrap` runs
// next to it on every Bash call and shares it (ADR 0013).
const guardBudget = 10 * time.Millisecond

var guardCommand = regexp.MustCompile(`\bhook (guard|secrets-wrap)\b`)

// budgetFor is the p95 ceiling of one hook: the generic one, or the guard's
// when that is stricter.
func budgetFor(command string, args []string, global time.Duration) time.Duration {
	if guardBudget < global && guardCommand.MatchString(command+" "+strings.Join(args, " ")) {
		return guardBudget
	}
	return global
}
