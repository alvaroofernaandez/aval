package lessons

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Validation errors. Validate joins every one that applies, so errors.Is
// answers for each.
var (
	ErrBodyTooLong    = errors.New("lessons: body is over the limit")
	ErrEmptyBody      = errors.New("lessons: body is empty")
	ErrNoTrigger      = errors.New("lessons: no trigger")
	ErrTrivialTrigger = errors.New("lessons: trigger matches everything")
	ErrBadRegex       = errors.New("lessons: command regex does not compile")
	ErrSlowRegex      = errors.New("lessons: command regex is too slow")
)

// regexBudget is how long one regex may take on the probe inputs.
const regexBudget = 20 * time.Millisecond

// Spec is a lesson as written: raw triggers and the full, untruncated body.
type Spec struct {
	Paths    []string
	Commands []string
	Body     string
}

// Validate reports every problem that would make the lesson dead or noisy:
// no body or one over MaxBody runes, no trigger, a glob or regex that matches
// everything, a regex that does not compile or is too slow.
func Validate(s Spec) error {
	var errs []error
	if strings.TrimSpace(s.Body) == "" {
		errs = append(errs, ErrEmptyBody)
	} else if utf8.RuneCountInString(s.Body) > MaxBody {
		errs = append(errs, ErrBodyTooLong)
	}
	n := 0
	for _, g := range s.Paths {
		if strings.TrimSpace(g) == "" {
			continue
		}
		n++
		if trivialGlob(g) {
			errs = append(errs, ErrTrivialTrigger)
		} else if _, err := regexp.Compile(globRegexp(g)); err != nil {
			errs = append(errs, ErrBadRegex)
		}
	}
	for _, c := range s.Commands {
		if strings.TrimSpace(c) == "" {
			continue
		}
		n++
		errs = append(errs, checkCommand(c))
	}
	if n == 0 {
		errs = append(errs, ErrNoTrigger)
	}
	return errors.Join(errs...)
}

// trivialGlob is a glob with nothing to tell one file from another.
func trivialGlob(g string) bool {
	return strings.Trim(g, "*?/{}, ") == ""
}

func checkCommand(c string) error {
	re, err := regexp.Compile(c)
	if err != nil {
		return ErrBadRegex
	}
	if re.MatchString("") {
		return ErrTrivialTrigger
	}
	return checkRegex(c, regexBudget, time.Now)
}

// checkRegex runs the regex over adversarial probes and fails when it takes
// longer than budget. Go's engine is linear, so this guards against a pattern
// that is merely huge, not against exponential backtracking.
func checkRegex(expr string, budget time.Duration, now func() time.Time) error {
	re, err := regexp.Compile(expr)
	if err != nil {
		return ErrBadRegex
	}
	start := now()
	for _, probe := range []string{
		strings.Repeat("a", 2048) + "!",
		strings.Repeat("ab ", 700) + "/x",
	} {
		re.MatchString(probe)
		if now().Sub(start) > budget {
			return ErrSlowRegex
		}
	}
	return nil
}

// ValidName reports whether name is safe as a lesson file name: lower case
// letters, digits, '.', '_' and '-', starting with a letter or digit.
func ValidName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || i > 0 && (r == '.' || r == '_' || r == '-')
		if !ok {
			return false
		}
	}
	return true
}
