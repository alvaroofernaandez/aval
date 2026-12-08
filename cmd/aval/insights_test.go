package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const insightsFixture = "testdata/insights/claude"

func insightsEnv(t *testing.T) (map[string]string, string) {
	t.Helper()
	home := t.TempDir()
	abs, err := filepath.Abs(insightsFixture)
	if err != nil {
		t.Fatal(err)
	}
	return withHomeVars(map[string]string{"HOME": home, "XDG_CONFIG_HOME": filepath.Join(home, "cfg"), "CLAUDE_CONFIG_DIR": abs}), home
}

func fixedInsightsClock(t *testing.T) {
	t.Helper()
	old := usageNow
	t.Cleanup(func() { usageNow = old })
	usageNow = func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }
}

func TestInsightsJSONMatchesTheGolden(t *testing.T) {
	fixedInsightsClock(t)
	env, _ := insightsEnv(t)
	r := runIn(t, env, "", "insights", "--since", "30d", "--json")
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	const golden = "testdata/insights.golden.json"
	if *updateGolden {
		if err := os.WriteFile(golden, []byte(r.stdout), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if r.stdout != string(want) {
		t.Errorf("insights --json changed (go test ./cmd/aval -run TestInsightsJSONMatchesTheGolden -update):\n%s", r.stdout)
	}
}

func TestInsightsReportsLeakNoContentInAnyFormat(t *testing.T) {
	fixedInsightsClock(t)
	env, _ := insightsEnv(t)
	for _, args := range [][]string{{"insights"}, {"insights", "--json"}} {
		r := runIn(t, env, "", args...)
		if r.code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, r.code, r.stderr)
		}
		for _, leak := range []string{"CANARY", "te dije que", "toques", "por favor", "cat "} {
			if strings.Contains(r.stdout+r.stderr, leak) {
				t.Errorf("%v leaks %q:\n%s", args, leak, r.stdout)
			}
		}
	}
}

func TestInsightsTextShowsEverySection(t *testing.T) {
	fixedInsightsClock(t)
	env, _ := insightsEnv(t)
	r := runIn(t, env, "", "insights", "--since", "30d")
	for _, h := range []string{"Ranking", "Complaints", "Tool errors", "Denials", "Skills", "Compactions", "Interruptions", "guard:secret-read", "aval-tdd"} {
		if !strings.Contains(r.stdout, h) {
			t.Errorf("text report lacks %q:\n%s", h, r.stdout)
		}
	}
}

func TestInsightsProjectAndSinceNarrowTheReport(t *testing.T) {
	fixedInsightsClock(t)
	env, _ := insightsEnv(t)
	all := runIn(t, env, "", "insights", "--json")
	recent := runIn(t, env, "", "insights", "--json", "--since", "30d")
	beta := runIn(t, env, "", "insights", "--json", "--since", "30d", "--project", "beta")
	if !strings.Contains(all.stdout, `"otra-vez"`) || strings.Contains(recent.stdout, `"otra-vez"`) {
		t.Errorf("--since must drop the October prompt:\nall=%s\nrecent=%s", all.stdout, recent.stdout)
	}
	if !strings.Contains(beta.stdout, `"revierte"`) || strings.Contains(beta.stdout, `"te-dije"`) {
		t.Errorf("--project beta: %s", beta.stdout)
	}
}

func TestInsightsWritesOnlyWithOutAndOpensNoNetwork(t *testing.T) {
	fixedInsightsClock(t)
	env, home := insightsEnv(t)
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("insights opened a network connection")
		return nil, errors.New("no network")
	})
	before := listTree(t, home)
	if r := runIn(t, env, "", "insights", "--json"); r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if after := listTree(t, home); after != before {
		t.Fatalf("insights wrote files:\nbefore %s\nafter  %s", before, after)
	}
	out := filepath.Join(home, "report.json")
	r := runIn(t, env, "", "insights", "--json", "--out", out)
	if r.code != 0 || r.stdout != "" {
		t.Fatalf("exit %d stdout %q stderr %q", r.code, r.stdout, r.stderr)
	}
	b, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(b), `"ranking"`) {
		t.Fatalf("report file: %v %q", err, b)
	}
}

func TestInsightsReportsInstalledSkillsNeverUsed(t *testing.T) {
	fixedInsightsClock(t)
	env, home := insightsEnv(t)
	for _, n := range []string{"aval-tdd", "never-used"} {
		dir := filepath.Join(home, ".claude", "skills", n)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: "+n+"\ndescription: d\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := runIn(t, env, "", "insights", "--json")
	if r.code != 0 || !strings.Contains(r.stdout, `"unused_skills": [`+"\n"+`    "never-used"`+"\n  ]") {
		t.Fatalf("exit %d stdout %s stderr %q", r.code, r.stdout, r.stderr)
	}
	if txt := runIn(t, env, "", "insights"); !strings.Contains(txt.stdout, "never-used") {
		t.Errorf("text report lacks the unused skill:\n%s", txt.stdout)
	}
}

func TestInsightsRejectsBadArguments(t *testing.T) {
	env, _ := insightsEnv(t)
	for _, args := range [][]string{{"insights", "--since", "soon"}, {"insights", "extra"}, {"insights", "--bogus"}} {
		r := runIn(t, env, "", args...)
		if r.code != 1 || !strings.Contains(r.stderr, "usage: aval insights") {
			t.Errorf("%v: exit %d stderr %q", args, r.code, r.stderr)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// listTree is every path under dir with its size, to compare before and after.
func listTree(t *testing.T, dir string) string {
	t.Helper()
	var sb strings.Builder
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, _ := d.Info()
		sb.WriteString(p + " " + info.Mode().String() + "\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return sb.String()
}
