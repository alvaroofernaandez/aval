package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tool(ts, id, name string) string {
	return `{"type":"assistant","timestamp":"` + ts + `","message":{"content":[{"type":"text","text":"hi"},{"type":"tool_use","id":"` + id + `","name":"` + name + `","input":{}}]}}`
}

func TestCountCallsByServerLast30Days(t *testing.T) {
	root := t.TempDir()
	since := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC).AddDate(0, 0, -30)
	lines := []string{
		tool("2026-11-27T10:00:00Z", "t1", "mcp__context7__query-docs"),
		tool("2026-11-26T10:00:00Z", "t2", "mcp__context7__resolve-library-id"),
		tool("2026-11-26T10:00:00Z", "t2", "mcp__context7__resolve-library-id"), // resumed transcript
		tool("2026-10-01T10:00:00Z", "t3", "mcp__context7__query-docs"),         // too old
		tool("2026-11-25T10:00:00Z", "t4", "mcp__claude_ai_Gmail__search_threads"),
		tool("2026-11-25T10:00:00Z", "t5", "mcp__plugin_engram_engram__mem_save"),
		tool("2026-11-25T10:00:00Z", "t6", "Bash"),
		`not json`,
	}
	if err := os.MkdirAll(filepath.Join(root, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "p", "a.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := CountCalls([]string{root, filepath.Join(root, "missing")}, since)
	if err != nil {
		t.Fatal(err)
	}
	if got["context7"] != 2 || got["claude_ai_Gmail"] != 1 || got["plugin_engram_engram"] != 1 || len(got) != 3 {
		t.Fatalf("got %v", got)
	}
}

func TestCallsForMatchesAServerByItsNormalisedName(t *testing.T) {
	counts := map[string]int{"claude_ai_Gmail": 4, "context7": 2}
	for name, want := range map[string]int{"claude.ai Gmail": 4, "context7": 2, "other": 0} {
		if got := CallsFor(counts, Server{Name: name}); got != want {
			t.Errorf("%q: %d, want %d", name, got, want)
		}
	}
}
