package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/agent/insights"
	"github.com/alvaroofernaandez/aval/internal/agent/transcript"
)

// BenchmarkInsightsPropose measures `aval insights --propose` (collection,
// drafts, validation against their payloads, patch and summary, without the
// prompt) over 500 synthetic sessions that repeat two tool errors, so two
// drafts come out. The budget of issue #48 is 5 s per op.
func BenchmarkInsightsPropose(b *testing.B) {
	claude, home, repo := b.TempDir(), b.TempDir(), b.TempDir()
	b.Chdir(repo)
	pad := strings.Repeat("x", 3000)
	for s := 0; s < 500; s++ {
		var sb strings.Builder
		for i := 0; i < 20; i++ {
			fmt.Fprintf(&sb, `{"type":"assistant","timestamp":"2026-11-20T09:00:00.000Z","message":{"role":"assistant","content":[{"type":"text","text":"%s"}]}}`+"\n", pad)
			fmt.Fprintf(&sb, `{"type":"user","timestamp":"2026-11-20T09:00:01.000Z","message":{"role":"user","content":"otra vez %s"}}`+"\n", pad)
			fmt.Fprintf(&sb, `{"type":"assistant","timestamp":"2026-11-20T09:00:02.000Z","message":{"role":"assistant","content":[{"type":"tool_use","id":"b%d","name":"Bash","input":{"command":"go test ./... %d"}},{"type":"tool_use","id":"e%d","name":"Edit","input":{"file_path":"/r/pkg/f%d.go"}}]}}`+"\n", i, i, i, i)
			fmt.Fprintf(&sb, `{"type":"user","timestamp":"2026-11-20T09:00:03.000Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"b%d","is_error":true,"content":"Exit code 1"},{"type":"tool_result","tool_use_id":"e%d","is_error":true,"content":"String to replace not found"}]}}`+"\n", i, i)
		}
		p := filepath.Join(claude, "projects", "p", fmt.Sprintf("s%d.jsonl", s))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(sb.String()), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	env := withHomeVars(map[string]string{"HOME": home, "XDG_CACHE_HOME": filepath.Join(home, "cache"), "CLAUDE_CONFIG_DIR": claude})
	c := cmdIO{stdout: &bytes.Buffer{}, env: func(k string) string { return env[k] }}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := insightsPropose(c, home, transcript.Options{}, insights.DefaultThreshold); err != nil {
			b.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "cache", "aval", "proposals", usageNow().Format("2006-01-02")+".patch")); err != nil {
		b.Fatalf("no patch was written: %v", err)
	}
}
