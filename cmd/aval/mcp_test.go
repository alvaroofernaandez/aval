package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type mcpJSON struct {
	WindowDays int `json:"window_days"`
	Servers    []struct {
		Name    string `json:"name"`
		Scope   string `json:"scope"`
		Enabled bool   `json:"enabled"`
		Hash    string `json:"hash"`
		Calls   int    `json:"calls_30d"`
		Cost    struct {
			Status string `json:"status"`
			Tokens int    `json:"tokens"`
		} `json:"cost"`
	} `json:"servers"`
	Recommend []string `json:"recommend"`
}

// mcpHome is a home with a user server, a local one that is off, a project
// server and a connector, and a transcript with calls to the user server.
func mcpHome(t *testing.T) (home, project, cache string) {
	t.Helper()
	home, project, cache = t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(home, ".claude.json"), `{
  "mcpServers": {"context7": {"command": "npx", "args": ["ctx7"], "env": {"TOKEN": "secret-token"}},
                 "idle": {"command": "idle-mcp"}},
  "claudeAiMcpEverConnected": ["claude.ai Gmail"],
  "projects": {`+jsonQuote(project)+`: {"disabledMcpServers": []}}
}`)
	writeFile(t, filepath.Join(project, ".mcp.json"), `{"mcpServers": {"proj": {"url": "https://x.example/mcp", "headers": {"Authorization": "Bearer secret"}}}}`)
	ts := time.Now().UTC().Add(-48 * time.Hour).Format(time.RFC3339)
	writeFile(t, filepath.Join(home, ".claude", "projects", "p", "s.jsonl"),
		`{"timestamp":"`+ts+`","message":{"content":[{"type":"tool_use","id":"u1","name":"mcp__context7__query-docs","input":{}}]}}`+"\n")
	return home, project, cache
}

func jsonQuote(s string) string { b, _ := json.Marshal(s); return string(b) }

func mcpCLI(t *testing.T, home, cache string, args ...string) invocation {
	t.Helper()
	env := map[string]string{"HOME": home, "USERPROFILE": home, "XDG_CACHE_HOME": cache, "AVAL_NO_UPDATE_CHECK": "1", "AVAL_LANG": "en"}
	return runIn(t, env, "", append([]string{"mcp"}, args...)...)
}

func TestMCP_ListsServersWithCallsAndNeverPrintsSecrets(t *testing.T) {
	home, project, cache := mcpHome(t)
	r := mcpCLI(t, home, cache, "--json", "--project", project)
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	if strings.Contains(r.stdout, "secret") {
		t.Fatalf("a secret leaked: %s", r.stdout)
	}
	var got mcpJSON
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("not JSON: %q", r.stdout)
	}
	by := map[string]int{}
	for i, s := range got.Servers {
		by[s.Name] = i
	}
	if len(got.Servers) != 4 || got.WindowDays != 30 {
		t.Fatalf("got %+v", got)
	}
	if c := got.Servers[by["context7"]]; c.Scope != "user" || !c.Enabled || c.Calls != 1 || c.Cost.Status != "no data" {
		t.Errorf("context7 %+v", c)
	}
	if got.Servers[by["claude.ai Gmail"]].Scope != "connector" || got.Servers[by["proj"]].Scope != "project" {
		t.Errorf("scopes %+v", got.Servers)
	}

	plain := mcpCLI(t, home, cache, "--project", project)
	if plain.code != 0 || !strings.Contains(plain.stdout, "context7") || !strings.Contains(plain.stdout, "estimate") {
		t.Errorf("plain output must list servers and say tokens are an estimate: %q", plain.stdout)
	}
}

func TestMCP_RecommendsTheIdleCostlyServerFromTheCache(t *testing.T) {
	home, project, cache := mcpHome(t)
	var list mcpJSON
	_ = json.Unmarshal([]byte(mcpCLI(t, home, cache, "--json", "--project", project).stdout), &list)
	entries := map[string]any{}
	for _, s := range list.Servers {
		if s.Name == "context7" || s.Name == "idle" {
			entries[s.Hash] = map[string]any{"status": "ok", "tokens": 4000, "tools": 3}
		}
	}
	b, _ := json.Marshal(map[string]any{"entries": entries})
	writeFile(t, filepath.Join(cache, "aval", "mcp-cost.json"), string(b))

	r := mcpCLI(t, home, cache, "--json", "--recommend", "--project", project)
	var got mcpJSON
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("not JSON: %q (%s)", r.stdout, r.stderr)
	}
	if len(got.Recommend) != 1 || got.Recommend[0] != "idle" {
		t.Fatalf("recommend = %v (context7 has calls; idle has none)", got.Recommend)
	}
}

func TestMCP_OffAndOnEditOnlyTheEnablementList(t *testing.T) {
	home, project, cache := mcpHome(t)
	if r := mcpCLI(t, home, cache, "off", "idle", "--project", project); r.code != 0 {
		t.Fatalf("off: %d %q", r.code, r.stderr)
	}
	raw, _ := os.ReadFile(filepath.Join(home, ".claude.json"))
	if !strings.Contains(string(raw), `"idle"`) || !strings.Contains(string(raw), "disabledMcpServers") {
		t.Fatalf("not switched off: %s", raw)
	}
	var list mcpJSON
	_ = json.Unmarshal([]byte(mcpCLI(t, home, cache, "--json", "--project", project).stdout), &list)
	for _, s := range list.Servers {
		if s.Name == "idle" && s.Enabled {
			t.Fatal("idle must be off")
		}
	}
	if r := mcpCLI(t, home, cache, "on", "idle", "--project", project); r.code != 0 {
		t.Fatalf("on: %d %q", r.code, r.stderr)
	}
	if r := mcpCLI(t, home, cache, "off", "claude.ai Gmail", "--project", project); r.code == 0 {
		t.Fatal("a connector cannot be switched here")
	}
	if r := mcpCLI(t, home, cache, "off", "nope", "--project", project); r.code == 0 {
		t.Fatal("an unknown server is an error")
	}
}
