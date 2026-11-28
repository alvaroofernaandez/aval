// Package hookprofile decides which hooks run, from one environment variable.
//
// Only the hooks in the table are gated. Safety gates and plumbing that are not
// listed (rate-guard, plan-gate, pre-push, repo-profile, relay-*) always run.
package hookprofile

import (
	"sort"
	"strings"
)

// EnvVar selects the profile.
const EnvVar = "AVAL_HOOK_PROFILE"

// Profile is how many hooks run.
type Profile int

// Profiles, from the fewest hooks to the most.
const (
	Minimal Profile = iota
	Standard
	Strict
)

func (p Profile) String() string {
	switch p {
	case Minimal:
		return "minimal"
	case Standard:
		return "standard"
	}
	return "strict"
}

// minimum is the lowest profile under which each gated hook runs.
var minimum = map[string]Profile{
	"guard":            Minimal,
	"lessons":          Minimal,
	"rtk-rewrite":      Standard,
	"fmt":              Standard,
	"design-gate":      Standard,
	"done-gate":        Strict,
	"design-shot-stop": Strict,
}

// Active reads the profile from the environment. An unset variable is strict;
// an unknown value is strict too, with a warning to show.
func Active(getenv func(string) string) (Profile, string) {
	v := strings.ToLower(strings.TrimSpace(getenv(EnvVar)))
	switch v {
	case "":
		return Strict, ""
	case "minimal":
		return Minimal, ""
	case "standard":
		return Standard, ""
	case "strict":
		return Strict, ""
	}
	return Strict, EnvVar + "=" + v + " is not minimal, standard or strict; using strict"
}

// Enabled reports whether hook runs under p. A hook outside the table always runs.
func Enabled(hook string, p Profile) bool {
	min, gated := minimum[hook]
	return !gated || p >= min
}

// Inactive lists the gated hooks that do not run under p, sorted.
func Inactive(p Profile) []string {
	var off []string
	for h := range minimum {
		if !Enabled(h, p) {
			off = append(off, h)
		}
	}
	sort.Strings(off)
	return off
}

// OffLine is the line a hook prints when the profile turns it off.
func OffLine(hook string, p Profile) string {
	return "aval hook " + hook + ": off under " + EnvVar + "=" + p.String()
}
