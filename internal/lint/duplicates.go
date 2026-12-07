package lint

import (
	"regexp"
	"strconv"
	"strings"
)

var headingRe = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)

// checkDuplicates: an agent rule file (AGENTS.md, CLAUDE.md) must not repeat a
// section under the same parent: the second copy drifts from the first.
func checkDuplicates(in Input) ([]Finding, int) {
	files := in.named("AGENTS.md", "CLAUDE.md")
	var out []Finding
	for _, p := range files {
		b, bad := in.read(p)
		if bad != nil {
			out = append(out, bad...)
			continue
		}
		seen := map[string]bool{}
		var parents []string
		fenced := false
		for i, line := range strings.Split(string(b), "\n") {
			if isFence(line) {
				fenced = !fenced
				continue
			}
			m := headingRe.FindStringSubmatch(line)
			if fenced || m == nil {
				continue
			}
			level := len(m[1])
			for len(parents) < level-1 {
				parents = append(parents, "")
			}
			parents = append(parents[:level-1], m[2])
			key := strings.Join(parents, "/") + "#" + strconv.Itoa(level)
			if seen[key] {
				out = append(out, Finding{Path: p, Line: i + 1, Ref: m[2], Message: "section " + m[2] + " is repeated"})
			}
			seen[key] = true
		}
	}
	return out, len(files)
}
