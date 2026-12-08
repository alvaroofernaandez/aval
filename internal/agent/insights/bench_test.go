package insights

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/agent/transcript"
)

// BenchmarkCollect measures the whole pipeline over a synthetic corpus of
// about 64 MiB in the shape of real transcripts: long assistant text (skipped
// by the marker scan), prompts, tool calls and failing results. The budget of
// issue #28 is 5 s per 500 MB, that is 100 MB/s; B/op shows the memory does
// not grow with the corpus.
func BenchmarkCollect(b *testing.B) {
	dir := b.TempDir()
	pad := strings.Repeat("x", 3000)
	var size int64
	for f := 0; f < 16; f++ {
		var sb strings.Builder
		for i := 0; i < 500; i++ {
			fmt.Fprintf(&sb, `{"type":"assistant","timestamp":"2026-11-20T09:00:00.000Z","message":{"role":"assistant","content":[{"type":"text","text":"%s"}]}}`+"\n", pad)
			fmt.Fprintf(&sb, `{"type":"user","timestamp":"2026-11-20T09:00:01.000Z","message":{"role":"user","content":"otra vez %s"}}`+"\n", pad)
			fmt.Fprintf(&sb, `{"type":"assistant","timestamp":"2026-11-20T09:00:02.000Z","message":{"role":"assistant","content":[{"type":"tool_use","id":"t%d-%d","name":"Bash","input":{"command":"%s"}}]}}`+"\n", f, i, pad)
			fmt.Fprintf(&sb, `{"type":"user","timestamp":"2026-11-20T09:00:03.000Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t%d-%d","is_error":true,"content":"Exit code 1 %s"}]}}`+"\n", f, i, pad)
		}
		size += int64(sb.Len())
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("s%d.jsonl", f)), []byte(sb.String()), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	b.SetBytes(size)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r, err := Collect(os.DirFS(dir), transcript.Options{})
		if err != nil || len(r.Errors) != 1 || r.Errors[0].Count != 16*500 {
			b.Fatalf("report = %+v, err %v", r, err)
		}
	}
}
