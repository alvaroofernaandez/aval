package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func call(ts, id, skill string) string {
	return `{"type":"assistant","timestamp":"` + ts + `","message":{"content":[{"type":"text","text":"hi"},{"type":"tool_use","id":"` + id + `","name":"Skill","input":{"skill":"` + skill + `"}}]}}`
}

func TestCountCalls_Last30Days(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	lines := []string{
		call("2026-11-27T10:00:00Z", "t1", "alpha"),
		call("2026-11-20T10:00:00Z", "t2", "alpha"),
		call("2026-11-20T10:00:00Z", "t2", "alpha"), // the same call in a resumed transcript
		call("2026-10-01T10:00:00Z", "t3", "alpha"), // older than 30 days
		call("2026-11-21T10:00:00Z", "t4", "beta"),
		call("2026-11-22T10:00:00Z", "t5", "engram:memory"),
		`{"type":"assistant","timestamp":"2026-11-22T10:00:00Z","message":{"content":[{"type":"tool_use","id":"t6","name":"Bash","input":{"command":"ls"}}]}}`,
		`not json at all`,
	}
	if err := os.MkdirAll(filepath.Join(root, "proj", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "proj", "sub", "a.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := CountCalls([]string{root, filepath.Join(root, "missing")}, now.AddDate(0, 0, -30))
	if err != nil {
		t.Fatal(err)
	}
	if got["alpha"] != 2 || got["beta"] != 1 || got["engram:memory"] != 1 || len(got) != 3 {
		t.Fatalf("calls %v, want alpha 2, beta 1, engram:memory 1", got)
	}
}
