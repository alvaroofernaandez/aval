package tests

import (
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
	needGit(t)
	// Only versioned entries count: an ignored local folder such as `.aval/` is not part of the repo.
	r := run(repo, nil, "", "git", "ls-files", "-co", "--exclude-standard")
	if r.Code != 0 {
		t.Fatalf("git ls-files: %s", r.Stderr)
	}
	top := map[string]bool{}
	for _, f := range strings.Split(strings.TrimSpace(r.Stdout), "\n") {
		first, _, _ := strings.Cut(f, "/")
		top[first] = true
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
