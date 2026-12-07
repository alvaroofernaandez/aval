package tests

import (
	"encoding/json"
	"runtime"
	"testing"
)

// `aval lint` replaced agnix: the harness configuration of this repository
// (skills, links, hooks, MCP files, agent rules) is validated by the binary
// itself, offline, in every `go test ./...`. Nothing here needs Node, and
// nothing is skipped: a rule that inspected no file fails the test.

type lintFinding struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Ref      string `json:"ref"`
	Message  string `json:"message"`
}

type lintReport struct {
	Findings []lintFinding  `json:"findings"`
	Checked  map[string]int `json:"checked"`
}

// lintKnown are errors the repository carries on purpose, each with its
// reason. It is a ratchet like archExceptions: a new error fails, and an entry
// whose error is gone fails too, so the list can only shrink.
var lintKnown = map[string]string{
	"md-links config/opencode/commands/agy.md": "tracked symlink to a personal path outside the repo (commit 616356a); dangling on every other machine",
}

func TestRepoLintHasNoErrors(t *testing.T) {
	t.Parallel()
	r := run(repo, isoEnv(t.TempDir()), "", avalBin(t), "lint", "--json", repo)
	if r.Code != 0 && r.Code != 1 {
		t.Fatalf("aval lint exited %d:\n%s", r.Code, r.Out())
	}
	var rep lintReport
	if err := json.Unmarshal([]byte(r.Stdout), &rep); err != nil {
		t.Fatalf("aval lint --json is not JSON: %v\n%s", err, r.Out())
	}

	for _, rule := range []string{"skill-frontmatter", "md-links", "hook-commands", "mcp-json", "agent-rules-duplicates"} {
		if rep.Checked[rule] == 0 {
			t.Errorf("rule %s inspected no file in the repo: a clean report would prove nothing", rule)
		}
	}

	seen := map[string]bool{}
	total := 0
	for _, f := range rep.Findings {
		if f.Severity != "error" {
			continue
		}
		total++
		key := f.Rule + " " + f.Path
		if _, ok := lintKnown[key]; ok {
			seen[key] = true
			continue
		}
		t.Errorf("%s:%d [%s] %s", f.Path, f.Line, f.Rule, f.Message)
	}
	if (total > 0) != (r.Code == 1) {
		t.Errorf("exit code %d with %d error finding(s)", r.Code, total)
	}
	// Windows without symlink rights checks the link out as a text file, so
	// the known error is not there; elsewhere a stale entry means it was fixed.
	if runtime.GOOS != "windows" {
		for key := range lintKnown {
			if !seen[key] {
				t.Errorf("lintKnown lists %q but aval lint no longer reports it: delete the entry", key)
			}
		}
	}
}
