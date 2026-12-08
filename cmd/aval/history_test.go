package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func historyLine(ts, cwd, text string) string {
	return `{"type":"user","cwd":"` + cwd + `","timestamp":"` + ts + `","message":{"role":"user","content":"` + text + `"}}` + "\n"
}

// historyEnv writes three sessions under a throwaway CLAUDE_CONFIG_DIR and
// returns the environment, the transcripts root and the cache base.
func historyEnv(t *testing.T) (env map[string]string, projects, cache string) {
	t.Helper()
	home, cfg := t.TempDir(), t.TempDir()
	cache = t.TempDir()
	projects = filepath.Join(cfg, "projects")
	files := map[string]string{
		"-w-app/a1.jsonl":  historyLine("2026-12-01T10:00:00Z", "/w/app", "fix the design hook that blocks edits"),
		"-w-app/a2.jsonl":  historyLine("2026-10-01T10:00:00Z", "/w/app", "write the changelog for the release"),
		"-w-site/s1.jsonl": historyLine("2026-11-25T09:00:00Z", "/w/my site", "deploy the docker image to staging"),
	}
	for name, body := range files {
		p := filepath.Join(projects, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env = withHomeVars(map[string]string{"HOME": home, "XDG_CONFIG_HOME": filepath.Join(home, "cfg"), "CLAUDE_CONFIG_DIR": cfg, "XDG_CACHE_HOME": cache})
	return env, projects, cache
}

func TestHistoryPrintsTheResumeCommandOfTheBestSession(t *testing.T) {
	fixedInsightsClock(t)
	env, _, _ := historyEnv(t)
	r := runIn(t, env, "", "history", "design hook")
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	const want = "1. app  2026-12-01\n   fix the design hook that blocks edits\n   cd /w/app && claude --resume a1\n"
	if r.stdout != want {
		t.Errorf("stdout:\n%s\nwant:\n%s", r.stdout, want)
	}
}

func TestHistoryJSONCarriesTheResumeCommand(t *testing.T) {
	fixedInsightsClock(t)
	env, _, _ := historyEnv(t)
	r := runIn(t, env, "", "history", "dockr", "--json")
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	var got []struct{ ID, Cwd, Resume string }
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil || len(got) != 1 {
		t.Fatalf("json: %v %q", err, r.stdout)
	}
	if got[0].ID != "s1" || got[0].Resume != "cd '/w/my site' && claude --resume s1" {
		t.Errorf("result: %+v", got[0])
	}
}

func TestHistoryFlagsMayFollowTheQuery(t *testing.T) {
	fixedInsightsClock(t)
	env, _, _ := historyEnv(t)
	cases := []struct {
		args []string
		want string // the ids printed, "" for none
	}{
		{[]string{"history", "the", "--project", "site"}, "s1"},
		{[]string{"history", "--project", "site", "the"}, "s1"},
		{[]string{"history", "the", "--since", "30d"}, "a1 s1"},
		{[]string{"history", "the", "--limit", "1", "--json"}, "a1"},
	}
	for _, c := range cases {
		r := runIn(t, env, "", c.args...)
		if r.code != 0 {
			t.Errorf("%v: exit %d stderr %q", c.args, r.code, r.stderr)
			continue
		}
		var ids []string
		for _, id := range []string{"a1", "a2", "s1"} {
			if strings.Contains(r.stdout, "--resume "+id) || strings.Contains(r.stdout, `"id":"`+id+`"`) {
				ids = append(ids, id)
			}
		}
		if got := strings.Join(ids, " "); got != c.want {
			t.Errorf("%v: got %q, want %q:\n%s", c.args, got, c.want, r.stdout)
		}
	}
}

func TestHistoryWithNoMatchExitsOneWithAMessage(t *testing.T) {
	fixedInsightsClock(t)
	env, _, _ := historyEnv(t)
	r := runIn(t, env, "", "history", "kubernetes")
	if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, "no session matches") {
		t.Errorf("exit %d stdout %q stderr %q", r.code, r.stdout, r.stderr)
	}
	var out bytes.Buffer
	err := runHistory([]string{"kubernetes"}, cmdIO{stdout: &out, env: envMap(env)})
	if !errors.Is(err, errNoHistory) {
		t.Errorf("err = %v, want errNoHistory", err)
	}
}

func TestHistoryWritesOnlyTheCacheAndOpensNoNetwork(t *testing.T) {
	fixedInsightsClock(t)
	env, projects, cache := historyEnv(t)
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("history opened a network connection")
		return nil, errors.New("no network")
	})
	home := env["HOME"]
	transcripts, homeBefore := listTree(t, projects), listTree(t, home)
	if r := runIn(t, env, "", "history", "hook"); r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if listTree(t, projects) != transcripts || listTree(t, home) != homeBefore {
		t.Error("history wrote outside the cache")
	}
	idx := filepath.Join(cache, "aval", "history.idx")
	if _, err := os.Stat(idx); err != nil {
		t.Fatalf("no index in the cache: %v", err)
	}
	if err := os.Remove(idx); err != nil {
		t.Fatal(err)
	}
	if r := runIn(t, env, "", "history", "hook"); r.code != 0 {
		t.Errorf("after deleting the index: exit %d, stderr %q", r.code, r.stderr)
	}
}

func TestHistoryRejectsBadArguments(t *testing.T) {
	env, _, _ := historyEnv(t)
	for _, args := range [][]string{{"history"}, {"history", "x", "--since", "soon"}, {"history", "x", "--limit", "0"}, {"history", "x", "--bogus"}} {
		r := runIn(t, env, "", args...)
		if r.code != 1 || !strings.Contains(r.stderr, "usage: aval history") {
			t.Errorf("%v: exit %d stderr %q", args, r.code, r.stderr)
		}
	}
}

func TestHistoryNeverStoresASecretTypedInAPrompt(t *testing.T) {
	fixedInsightsClock(t)
	env, projects, cache := historyEnv(t)
	const token = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	body := historyLine("2026-12-02T10:00:00Z", "/w/app", "rotate "+token+" in the vault")
	if err := os.WriteFile(filepath.Join(projects, "-w-app", "sec.jsonl"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"history", "vault"}, {"history", "vault", "--json"}} {
		r := runIn(t, env, "", args...)
		if r.code != 0 || strings.Contains(r.stdout+r.stderr, "abcdefghijklmnop") {
			t.Errorf("%v: exit %d, output holds the token:\n%s%s", args, r.code, r.stdout, r.stderr)
		}
	}
	b, err := os.ReadFile(filepath.Join(cache, "aval", "history.idx"))
	if err != nil || strings.Contains(string(b), "abcdefghijklmnop") {
		t.Errorf("index file: err=%v, holds the token: %s", err, b)
	}
}
