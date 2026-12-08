package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/agent/insights"
	"github.com/alvaroofernaandez/aval/internal/agent/lessons"
)

// secretSentinel has the shape of a GitHub token: it must never reach output.
const secretSentinel = "ghp_AbCdEfGhIjKlMnOpQrStUvWxYz0123456789"

// proposeEnv is a scratch machine with `sessions` transcripts, each holding one
// failed `go test` call, a cache folder and a repository folder (the cwd).
type proposeEnv struct {
	t     *testing.T
	env   map[string]string
	cache string
	repo  string
}

func newProposeEnv(t *testing.T, sessions int) *proposeEnv {
	t.Helper()
	fixedInsightsClock(t)
	home, claude, repo := t.TempDir(), t.TempDir(), t.TempDir()
	for i := 1; i <= sessions; i++ {
		line := func(s string) string { return s + "\n" }
		body := line(`{"type":"assistant","timestamp":"2026-12-01T10:00:02Z","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"go test ./... `+secretSentinel+`"}}]}}`) +
			line(`{"type":"user","timestamp":"2026-12-01T10:00:03Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"Exit code 1"}]}}`)
		p := filepath.Join(claude, "projects", "alpha", fmt.Sprintf("s%d.jsonl", i))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(repo, "config", "claude", "lessons"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	cache := filepath.Join(home, "cache")
	return &proposeEnv{t: t, cache: cache, repo: repo, env: withHomeVars(map[string]string{
		"HOME": home, "XDG_CACHE_HOME": cache, "CLAUDE_CONFIG_DIR": claude,
	})}
}

func (e *proposeEnv) patchPath() string {
	return filepath.Join(e.cache, "aval", "proposals", "2026-12-08.patch")
}

func (e *proposeEnv) lessonFile() string {
	return filepath.Join(e.repo, "config", "claude", "lessons", "insights-bash-exit-nonzero.md")
}

func TestInsightsProposeWritesOneValidatedLessonPatch(t *testing.T) {
	e := newProposeEnv(t, 3)
	r := runIn(t, e.env, "", "insights", "--propose")
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	raw, err := os.ReadFile(e.patchPath())
	if err != nil {
		t.Fatal(err)
	}
	p, err := insights.ParsePatch(string(raw))
	if err != nil || len(p.Files) != 1 {
		t.Fatalf("patch = %+v, err %v", p, err)
	}
	spec, ok := lessons.ParseSpec(p.Files[0].Content)
	if !ok || lessons.Validate(spec) != nil {
		t.Errorf("the proposed lesson is not valid: %q", p.Files[0].Content)
	}
	for _, want := range []string{"insights-bash-exit-nonzero", "3 occurrences in 3 sessions", "s1", "2026-12-01", "[redacted]"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("summary lacks %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout+string(raw), secretSentinel) {
		t.Errorf("a secret reached the summary or the patch")
	}
}

func TestInsightsProposeWithTooFewFindingsSaysSoAndExitsZero(t *testing.T) {
	e := newProposeEnv(t, 2)
	r := runIn(t, e.env, "", "insights", "--propose")
	if r.code != 0 || !strings.Contains(r.stdout, "not enough") {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if _, err := os.Stat(e.patchPath()); !os.IsNotExist(err) {
		t.Errorf("a patch was written without evidence: %v", err)
	}
}

func TestInsightsApplyShowsTheDiffAndWritesOnlyTheProposedLesson(t *testing.T) {
	e := newProposeEnv(t, 3)
	runIn(t, e.env, "", "insights", "--propose")
	patch, _ := os.ReadFile(e.patchPath())
	r := runIn(t, e.env, "y\n", "insights", "--apply")
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "+++ b/config/claude/lessons/insights-bash-exit-nonzero.md") {
		t.Errorf("the diff was not shown:\n%s", r.stdout)
	}
	p, _ := insights.ParsePatch(string(patch))
	got, err := os.ReadFile(e.lessonFile())
	if err != nil || string(got) != p.Files[0].Content {
		t.Fatalf("lesson = %q, err %v", got, err)
	}
	var written []string
	filepath.WalkDir(e.repo, func(path string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			written = append(written, path)
		}
		return nil
	})
	if len(written) != 1 {
		t.Errorf("apply wrote %v, want only the lesson", written)
	}
	if _, err := os.Stat(e.patchPath()); !os.IsNotExist(err) {
		t.Errorf("an applied proposal must not stay pending: %v", err)
	}
}

func TestInsightsApplyWithoutConfirmationWritesNothing(t *testing.T) {
	for _, answer := range []string{"", "\n", "maybe\n"} {
		e := newProposeEnv(t, 3)
		runIn(t, e.env, "", "insights", "--propose")
		r := runIn(t, e.env, answer, "insights", "--apply")
		if r.code != 0 {
			t.Fatalf("%q: exit %d, stderr %q", answer, r.code, r.stderr)
		}
		if _, err := os.Stat(e.lessonFile()); !os.IsNotExist(err) {
			t.Errorf("%q: a lesson was written without confirmation: %v", answer, err)
		}
		if _, err := os.Stat(e.patchPath()); err != nil {
			t.Errorf("%q: the proposal must stay pending: %v", answer, err)
		}
	}
}

func TestInsightsRejectedFindingsAreNotProposedAgain(t *testing.T) {
	e := newProposeEnv(t, 3)
	runIn(t, e.env, "", "insights", "--propose")
	r := runIn(t, e.env, "n\n", "insights", "--apply")
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if _, err := os.Stat(e.lessonFile()); !os.IsNotExist(err) {
		t.Errorf("a rejected lesson was written: %v", err)
	}
	again := runIn(t, e.env, "", "insights", "--propose")
	if again.code != 0 || !strings.Contains(again.stdout, "not enough") {
		t.Errorf("a rejected finding came back: exit %d, %q", again.code, again.stdout)
	}
}

func TestInsightsApplyNeverOverwritesALesson(t *testing.T) {
	e := newProposeEnv(t, 3)
	runIn(t, e.env, "", "insights", "--propose")
	if err := os.WriteFile(e.lessonFile(), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := runIn(t, e.env, "y\n", "insights", "--apply")
	if r.code == 0 {
		t.Errorf("apply over an existing lesson succeeded")
	}
	if got, _ := os.ReadFile(e.lessonFile()); string(got) != "mine\n" {
		t.Errorf("lesson was changed: %q", got)
	}
}

func TestInsightsApplyRefusesAForeignPatch(t *testing.T) {
	e := newProposeEnv(t, 0)
	if err := os.MkdirAll(filepath.Dir(e.patchPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	evil := "diff --git a/../x b/../x\nnew file mode 100644\n--- /dev/null\n+++ b/../x\n@@ -0,0 +1,1 @@\n+pwned\n"
	if err := os.WriteFile(e.patchPath(), []byte(evil), 0o600); err != nil {
		t.Fatal(err)
	}
	r := runIn(t, e.env, "y\n", "insights", "--apply")
	if r.code == 0 {
		t.Errorf("a foreign patch was applied")
	}
	if _, err := os.Stat(filepath.Join(e.repo, "..", "x")); !os.IsNotExist(err) {
		t.Errorf("a file outside the lesson folder exists: %v", err)
	}
}

func TestInsightsProposeAndApplyRefuseReportFlags(t *testing.T) {
	e := newProposeEnv(t, 0)
	for _, args := range [][]string{{"insights", "--propose", "--json"}, {"insights", "--apply", "--out", "x"}, {"insights", "--propose", "--apply"}} {
		if r := runIn(t, e.env, "", args...); r.code == 0 || !strings.Contains(r.stderr, "usage") {
			t.Errorf("%v: exit %d, stderr %q, want a usage error", args, r.code, r.stderr)
		}
	}
}
