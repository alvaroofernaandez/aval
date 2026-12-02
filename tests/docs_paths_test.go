package tests

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

var backticked = regexp.MustCompile("`([^`\\s]+)`")

// repoPath reports a backticked token that names a file or folder of this
// repo: its first segment is a top-level entry and it has no placeholder.
func repoPath(tok string, top map[string]bool) bool {
	if strings.ContainsAny(tok, "<>*$~{}|:?") || strings.HasPrefix(tok, "-") {
		return false
	}
	first, _, found := strings.Cut(strings.TrimPrefix(tok, "./"), "/")
	return found && top[first]
}

// TestDocsPathsExist fails on a path named in the agent instructions, the
// design contract or the README that no longer exists. ADRs are left out: they record
// decisions, and a package they name may since be gone or still to come.
func TestDocsPathsExist(t *testing.T) {
	entries, err := os.ReadDir(repo)
	if err != nil {
		t.Fatal(err)
	}
	top := map[string]bool{}
	for _, e := range entries {
		top[e.Name()] = true
	}
	for _, doc := range []string{"AGENTS.md", ".agents/DESIGN.md", "ARCHITECTURE.md", "README.md"} {
		text := read(t, doc)
		for _, m := range backticked.FindAllStringSubmatch(text, -1) {
			tok := strings.TrimSuffix(m[1], ".")
			if repoPath(tok, top) && !exists(p(strings.TrimPrefix(tok, "./"))) {
				t.Errorf("%s names %s, which does not exist", doc, tok)
			}
		}
	}
}
