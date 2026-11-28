package mcp

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// machine is a HOME with a user server, a local one, a project .mcp.json, a
// disabled server of each kind and two claude.ai connectors.
func machine(t *testing.T) (home, proj string) {
	t.Helper()
	home, proj = t.TempDir(), filepath.Join(t.TempDir(), "app")
	cfg := `{
  "mcpServers": {"context7": {"type": "stdio", "command": "npx", "args": ["-y", "ctx7"], "env": {"TOKEN": "secret-token"}}},
  "claudeAiMcpEverConnected": ["claude.ai Gmail", "claude.ai Google Drive"],
  "projects": {
    ` + jsonString(proj) + `: {
      "mcpServers": {"local-db": {"command": "db-mcp"}, "off-one": {"type": "http", "url": "https://x.example/mcp", "headers": {"Authorization": "Bearer secret"}}},
      "disabledMcpServers": ["off-one"],
      "disabledMcpjsonServers": ["proj-off"]
    }
  }
}`
	write(t, filepath.Join(home, ".claude.json"), cfg)
	write(t, filepath.Join(proj, ".mcp.json"), `{"mcpServers": {"proj-on": {"command": "a"}, "proj-off": {"type": "sse", "url": "https://y.example/sse"}}}`)
	return home, proj
}

func TestListReadsTheFourSources(t *testing.T) {
	home, proj := machine(t)
	got, err := List(home, proj)
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		Name, Scope, Project, Transport string
		Enabled                         bool
	}
	var rows []row
	for _, s := range got {
		rows = append(rows, row{s.Name, s.Scope, s.Project, s.Transport, s.Enabled})
	}
	want := []row{
		{"context7", "user", "", "stdio", true},
		{"local-db", "local", proj, "stdio", true},
		{"off-one", "local", proj, "http", false},
		{"proj-off", "project", proj, "sse", false},
		{"proj-on", "project", proj, "stdio", true},
		{"claude.ai Gmail", "connector", "", "claude.ai", true},
		{"claude.ai Google Drive", "connector", "", "claude.ai", true},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got  %+v\nwant %+v", rows, want)
	}
}

func TestListNeverCarriesEnvOrHeaderValues(t *testing.T) {
	home, proj := machine(t)
	got, _ := List(home, proj)
	for _, s := range got {
		if b := s.String(); containsAny(b, "secret-token", "Bearer secret") {
			t.Errorf("%s leaks a secret: %s", s.Name, b)
		}
	}
}

func TestListMissingFilesIsEmptyNotAnError(t *testing.T) {
	got, err := List(t.TempDir(), t.TempDir())
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v %v", got, err)
	}
}

func TestListBadJSONIsAnError(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, ".claude.json"), `{nope`)
	if _, err := List(home, ""); err == nil {
		t.Fatal("want an error naming the file")
	}
}

func TestHashChangesWithTheDefinition(t *testing.T) {
	home, proj := machine(t)
	a, _ := List(home, proj)
	write(t, filepath.Join(home, ".claude.json"), `{"mcpServers": {"context7": {"command": "npx", "args": ["-y", "ctx7@2"]}}}`)
	b, _ := List(home, proj)
	if a[0].Hash == "" || a[0].Hash == b[0].Hash {
		t.Fatalf("hash %q vs %q", a[0].Hash, b[0].Hash)
	}
}
