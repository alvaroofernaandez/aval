package tests

import (
	"strings"
	"testing"
)

// The review and explica output styles are versioned here and linked into
// ~/.claude/output-styles by the manifest. Each costs context only while
// selected, so it stays under the 2000-character budget of issue #53.
func TestOutputStylesAreWellFormedAndInstalled(t *testing.T) {
	manifest := read(t, "install.manifest")
	isTrue(t, "the manifest links the output-styles directory",
		has(`^config/claude/output-styles +\.claude/output-styles$`, manifest))

	cases := []struct {
		name  string
		needs []string
	}{
		{"review", []string{"severity", "path:line", "fix", "no findings"}},
		{"explica", []string{"Spanish", "problem", "cause", "decision", "discarded alternative"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := read(t, "config/claude/output-styles/"+c.name+".md")
			isTrue(t, "frontmatter opens the file", strings.HasPrefix(text, "---\n"))
			end := strings.Index(text[4:], "\n---\n")
			isTrue(t, "frontmatter is closed", end > 0)
			fm := text[4 : 4+end]
			isTrue(t, "name matches the file", has(`^name: `+c.name+`$`, fm))
			isTrue(t, "has a description", has(`^description: .+`, fm))
			isTrue(t, "states keep-coding-instructions", has(`^keep-coding-instructions: (true|false)$`, fm))
			isTrue(t, "states a version", has(`^version: \d+\.\d+\.\d+$`, fm))
			isTrue(t, "under 2000 characters", len([]rune(text)) < 2000)
			low := strings.ToLower(text)
			for _, n := range c.needs {
				isTrue(t, "mentions "+n, strings.Contains(low, strings.ToLower(n)))
			}
		})
	}
}
