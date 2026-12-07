package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/lint"
)

func runLintIn(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	env := envMap(withHomeVars(map[string]string{"HOME": t.TempDir(), "PATH": ""}))
	err := dispatch(append([]string{"lint"}, args...), cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, env: env})
	return out.String(), err
}

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for p, c := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func lintJSON(t *testing.T, out string) lint.Report {
	t.Helper()
	var r lint.Report
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("lint --json is not JSON: %v\n%s", err, out)
	}
	return r
}

func TestLintCleanFolderExitsZeroAndReportsWhatItChecked(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"skills/a/SKILL.md": "---\nname: a\ndescription: d\n---\n",
		"settings.json":     `{"statusLine":{"command":"\"$a\" statusline"},"hooks":{"Stop":[{"hooks":[{"command":"\"$a\" hook guard"}]}]}}`,
	})
	out, err := runLintIn(t, dir, "--json")
	if err != nil {
		t.Fatalf("clean folder: %v", err)
	}
	r := lintJSON(t, out)
	if len(r.Findings) != 0 || r.Checked["skill-frontmatter"] != 1 || r.Checked["hook-commands"] != 1 {
		t.Errorf("report = %+v", r)
	}
}

func TestLintErrorsExitWithChecksFailedAndWarningsDoNot(t *testing.T) {
	bad := writeTree(t, map[string]string{
		"settings.json": `{"hooks":{"Stop":[{"hooks":[{"command":"\"$a\" hook nope"}]}]}}`,
		"docs/a.md":     "[x](missing.md)\n",
	})
	out, err := runLintIn(t, "--json", bad)
	if !errors.Is(err, errChecksFailed) {
		t.Fatalf("err = %v, want errChecksFailed", err)
	}
	var refs []string
	for _, f := range lintJSON(t, out).Findings {
		refs = append(refs, f.Rule+":"+f.Ref)
	}
	if want := []string{"md-links:missing.md", "hook-commands:nope"}; !slices.Equal(refs, want) {
		t.Errorf("findings = %v, want %v", refs, want)
	}

	warn := writeTree(t, map[string]string{"AGENTS.md": "# T\n## A\n## A\n"})
	if _, err := runLintIn(t, warn); err != nil {
		t.Errorf("a warning must not fail the run: %v", err)
	}
}

func TestLintTextNamesTheFileAndLine(t *testing.T) {
	dir := writeTree(t, map[string]string{"docs/a.md": "ok\n[x](missing.md)\n"})
	out, err := runLintIn(t, dir)
	if !errors.Is(err, errChecksFailed) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out, "docs/a.md:2") {
		t.Errorf("text output has no file:line:\n%s", out)
	}
}

func TestLintMissingFolderIsAnErrorNotACleanRun(t *testing.T) {
	_, err := runLintIn(t, filepath.Join(t.TempDir(), "nope"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want fs.ErrNotExist", err)
	}
}

func TestLintRejectsExtraArguments(t *testing.T) {
	var ue *usageError
	if _, err := runLintIn(t, "a", "b"); !errors.As(err, &ue) {
		t.Errorf("err = %v, want a usage error", err)
	}
}

// hookNames feeds the lint rule and the usage text; this keeps it equal to the
// names runHook dispatches, which a new case would otherwise leave behind.
func TestHookNamesAreTheCasesOfRunHook(t *testing.T) {
	src, err := os.ReadFile("agent_hook.go")
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)
	body = body[strings.Index(body, "func runHook"):strings.Index(body, "// hookAllowed")]
	var cases []string
	for _, m := range regexp.MustCompile(`case ((?:"[a-z-]+"(?:, )?)+):`).FindAllStringSubmatch(body, -1) {
		for _, n := range strings.Split(m[1], ", ") {
			cases = append(cases, strings.Trim(n, `"`))
		}
	}
	got := slices.Clone(hookNames)
	slices.Sort(got)
	slices.Sort(cases)
	if !slices.Equal(got, cases) {
		t.Errorf("hookNames = %v, runHook cases = %v", got, cases)
	}
}
