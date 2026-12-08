package history

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// syntheticIndex is n sessions of maxTerms distinct words each.
func syntheticIndex(n int) Index {
	idx := Index{Version: Version}
	for i := 0; i < n; i++ {
		s := Session{Key: fmt.Sprint("r/p/", i), ID: fmt.Sprint(i), Project: "p", Cwd: "/w/p", Last: time.Unix(int64(i), 0), Prompt: "synthetic"}
		for j := 0; j < maxTerms; j++ {
			s.Terms = append(s.Terms, fmt.Sprintf("word%dx%d", i%97, j))
		}
		idx.Sessions = append(idx.Sessions, s)
	}
	return idx
}

// BenchmarkSearch5000 is the issue's budget: a search under 300 ms with 5,000
// indexed sessions. The query has a typo, the slowest path (no exact hit).
func BenchmarkSearch5000(b *testing.B) {
	idx := syntheticIndex(5000)
	q := Query{Text: "wrod3x7 word"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Search(idx, q)
	}
}

func BenchmarkBuild200Files(b *testing.B) {
	fsys := fstest.MapFS{}
	for i := 0; i < 200; i++ {
		fsys[fmt.Sprintf("p/%d.jsonl", i)] = &fstest.MapFile{Data: []byte(tline("2026-12-01T10:00:00Z", "/w/p", "fix the design hook that blocks edits"))}
	}
	roots := []Root{{Name: "r", FS: fsys}}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Build(Index{}, roots, nil)
	}
}

// BenchmarkBuildThroughput indexes a synthetic corpus on disk, a few tens of MB
// of transcripts with prompts, assistant lines that all carry a tool call, so every line is fully parsed, and
// reports MB/s: 100 MB/s puts the issue's 1 GB first index under 10 s.
func BenchmarkBuildThroughput(b *testing.B) {
	dir := b.TempDir()
	filler := strings.Repeat("x", 3000)
	var total int64
	for f := 0; f < 20; f++ {
		var sb strings.Builder
		for i := 0; i < 1000; i++ {
			sb.WriteString(tline("2026-12-01T10:00:00Z", "/w/p", fmt.Sprintf("prompt %d of file %d about the design hook", i, f)))
			fmt.Fprintf(&sb, `{"type":"assistant","timestamp":"2026-12-01T10:00:01Z","message":{"role":"assistant","content":[{"type":"text","text":"%s"},{"type":"tool_use","id":"t","name":"Bash","input":{"command":"ls"}}]}}`+"\n", filler)
		}
		p := filepath.Join(dir, "proj", fmt.Sprintf("s%d.jsonl", f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(sb.String()), 0o644); err != nil {
			b.Fatal(err)
		}
		total += int64(sb.Len())
	}
	roots := []Root{{Name: "r", FS: os.DirFS(dir)}}
	b.SetBytes(total)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, st := Build(Index{}, roots, nil); st.Scanned != 20 {
			b.Fatalf("scanned %d files", st.Scanned)
		}
	}
}
