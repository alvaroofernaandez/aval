package insights

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ErrBadPatch is a patch that is not one this package wrote: anything but new
// lesson files under config/claude/lessons.
var ErrBadPatch = errors.New("insights: not a lesson proposal")

// File is a new file a proposal creates.
type File struct{ Path, Content string }

// Patch is a parsed proposal: the files it creates and the findings behind it.
type Patch struct {
	Files []File
	Keys  []string
}

const keyPrefix = "# finding: "

// BuildPatch writes files as a unified diff that creates them, headed by the
// findings they answer. git apply skips the header lines.
func BuildPatch(files []File, keys []string) string {
	var b strings.Builder
	b.WriteString("# aval insights proposal\n")
	for _, k := range keys {
		b.WriteString(keyPrefix + k + "\n")
	}
	for _, f := range files {
		lines := strings.Split(strings.TrimSuffix(f.Content, "\n"), "\n")
		fmt.Fprintf(&b, "diff --git a/%[1]s b/%[1]s\nnew file mode 100644\n--- /dev/null\n+++ b/%[1]s\n@@ -0,0 +1,%d @@\n", f.Path, len(lines))
		for _, l := range lines {
			b.WriteString("+" + l + "\n")
		}
	}
	return b.String()
}

var (
	lessonPath = regexp.MustCompile(`^config/claude/lessons/[a-z0-9][a-z0-9._-]*\.md$`)
	hunkRe     = regexp.MustCompile(`^@@ -0,0 \+1,([0-9]+) @@$`)
)

// ParsePatch reads a proposal back, refusing anything BuildPatch does not
// write: the only thing a proposal may do is create lesson files.
func ParsePatch(s string) (Patch, error) {
	lines := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	var p Patch
	i := 0
	for ; i < len(lines) && !strings.HasPrefix(lines[i], "diff --git "); i++ {
		if k, ok := strings.CutPrefix(lines[i], keyPrefix); ok {
			p.Keys = append(p.Keys, k)
		}
	}
	for i < len(lines) {
		f, next, err := parseFile(lines, i)
		if err != nil {
			return Patch{}, err
		}
		p.Files, i = append(p.Files, f), next
	}
	if len(p.Files) == 0 {
		return Patch{}, ErrBadPatch
	}
	return p, nil
}

// parseFile reads the file block that starts at lines[i] and returns the
// index after it.
func parseFile(lines []string, i int) (File, int, error) {
	const hdr = 5
	if i+hdr > len(lines) {
		return File{}, 0, ErrBadPatch
	}
	path, ok := strings.CutPrefix(lines[i], "diff --git a/")
	path, _, _ = strings.Cut(path, " b/")
	m := hunkRe.FindStringSubmatch(lines[i+4])
	if !ok || !lessonPath.MatchString(path) || m == nil ||
		lines[i+1] != "new file mode 100644" || lines[i+2] != "--- /dev/null" || lines[i+3] != "+++ b/"+path {
		return File{}, 0, ErrBadPatch
	}
	var n int
	fmt.Sscanf(m[1], "%d", &n)
	end := i + hdr + n
	if n == 0 || end > len(lines) {
		return File{}, 0, ErrBadPatch
	}
	var b strings.Builder
	for _, l := range lines[i+hdr : end] {
		body, ok := strings.CutPrefix(l, "+")
		if !ok {
			return File{}, 0, ErrBadPatch
		}
		b.WriteString(body + "\n")
	}
	return File{Path: path, Content: b.String()}, end, nil
}
