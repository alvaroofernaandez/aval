package budget

import (
	"fmt"
	"io"
	"regexp"
	"strings"
)

var hookNameRe = regexp.MustCompile(`\bhook\s+([a-z][a-z-]*)`)

// hookName is the NAME of an `aval hook NAME` command, or "".
func hookName(h hookSpec) string {
	m := hookNameRe.FindStringSubmatch(h.command + " " + strings.Join(h.args, " "))
	if m == nil {
		return ""
	}
	return m[1]
}

// renderProfile says which hook profile was measured and what it left out.
func renderProfile(w io.Writer, r *Report) {
	if r.Profile == "" {
		return
	}
	fmt.Fprintf(w, "hook profile: %s", r.Profile)
	if len(r.Skipped) > 0 {
		fmt.Fprintf(w, " (not measured, off: %s)", strings.Join(r.Skipped, ", "))
	}
	fmt.Fprintln(w)
}
