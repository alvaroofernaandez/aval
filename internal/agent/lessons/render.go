package lessons

import "strings"

// Render writes s as a lesson file that Parse reads back.
func Render(s Spec) string {
	var b strings.Builder
	b.WriteString("---\n")
	section := func(key string, vals []string) {
		if len(vals) == 0 {
			return
		}
		b.WriteString(key + ":\n")
		for _, v := range vals {
			b.WriteString("  - " + quote(v) + "\n")
		}
	}
	section("triggers", s.Paths)
	section("commands", s.Commands)
	b.WriteString("---\n" + strings.TrimSpace(s.Body) + "\n")
	return b.String()
}

// quote single-quotes v, which the frontmatter reader strips as is. A value
// holding a single quote is written bare: the reader only unwraps a matching
// pair at both ends.
func quote(v string) string {
	if strings.Contains(v, "'") {
		return v
	}
	return "'" + v + "'"
}
