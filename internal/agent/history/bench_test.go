package history

import (
	"fmt"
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
		Build(Index{}, roots)
	}
}
