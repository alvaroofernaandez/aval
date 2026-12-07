package tests

import (
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/testenv"
)

// The owner's ~/.claude/output-styles is a real directory with their own styles;
// installing ours must add beside them, never displace the directory.
func TestInstallKeepsTheUsersOwnOutputStyles(t *testing.T) {
	testenv.SkipWindows(t, "asserts Unix symlinks")
	s := newSandbox(t)
	s.put(".claude/output-styles/neutral.md", "mine\n")
	s.install()
	eq(t, "keeps the user's own style", "mine", s.cat(".claude/output-styles/neutral.md"))
	isTrue(t, "the output-styles directory stays a real directory", !s.isLink(".claude/output-styles"))
	for _, n := range []string{"review", "explica"} {
		eq(t, "links "+n, p("config/claude/output-styles/"+n+".md"), s.readlink(".claude/output-styles/"+n+".md"))
	}
}

// The review and explica output styles are versioned here and linked into
// ~/.claude/output-styles by the manifest. Each costs context only while
// selected, so it stays under the 2000-character budget of issue #53.
func TestOutputStylesAreWellFormedAndInstalled(t *testing.T) {
	manifest := read(t, "install.manifest")
	// Per file: the user's own styles live in the same directory.
	isTrue(t, "the manifest never links the output-styles directory itself",
		!has(`^config/claude/output-styles +\.claude/output-styles$`, manifest))
	for _, n := range []string{"review", "explica"} {
		isTrue(t, "the manifest links "+n+".md",
			has(`^config/claude/output-styles/`+n+`\.md +\.claude/output-styles/`+n+`\.md$`, manifest))
	}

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
