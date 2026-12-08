package insights

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/alvaroofernaandez/aval/internal/agent/transcript"
)

// repeatReader serves block over and over until size bytes were read, so a
// corpus of any size costs no memory or disk.
type repeatReader struct {
	fs.File
	block []byte
	left  int64
	off   int
}

func (r *repeatReader) Read(p []byte) (int, error) {
	if r.left <= 0 {
		return 0, io.EOF
	}
	n := copy(p, r.block[r.off:])
	if int64(n) > r.left {
		n = int(r.left)
	}
	r.off = (r.off + n) % len(r.block)
	r.left -= int64(n)
	return n, nil
}

type virtualFS struct {
	fstest.MapFS
	block []byte
	size  int64
}

func (v virtualFS) Open(name string) (fs.File, error) {
	f, err := v.MapFS.Open(name)
	if err != nil || name != "big.jsonl" {
		return f, err
	}
	return &repeatReader{File: f, block: v.block, left: v.size}, nil
}

// BenchmarkCollect1GiB is acceptance criterion AC-9 of issue #28: a 1 GiB
// history streams through with bounded memory. The corpus is generated on the
// fly, so the only memory is the pipeline's; heap-sys-MB is the heap the Go
// runtime took from the system (it never shrinks during the run, so it is the
// peak) and must stay far below the corpus.
// Run: go test ./internal/agent/insights -run '^$' -bench Collect1GiB -benchmem -benchtime=1x
func BenchmarkCollect1GiB(b *testing.B) {
	const size = 1 << 30
	pad := strings.Repeat("x", 3000)
	var sb strings.Builder
	fmt.Fprintf(&sb, `{"type":"user","timestamp":"2026-11-20T09:00:01.000Z","message":{"role":"user","content":"otra vez %s"}}`+"\n", pad)
	fmt.Fprintf(&sb, `{"type":"assistant","timestamp":"2026-11-20T09:00:02.000Z","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"%s"}}]}}`+"\n", pad)
	fmt.Fprintf(&sb, `{"type":"user","timestamp":"2026-11-20T09:00:03.000Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"Exit code 1 %s"}]}}`+"\n", pad)
	v := virtualFS{MapFS: fstest.MapFS{"big.jsonl": {}}, block: []byte(sb.String()), size: size}
	b.SetBytes(size)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r, err := Collect(v, transcript.Options{})
		if err != nil || len(r.Errors) != 1 {
			b.Fatalf("report = %+v, err %v", r, err)
		}
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	b.ReportMetric(float64(ms.HeapSys)/(1<<20), "heap-sys-MB")
	if ms.HeapSys > size/8 {
		b.Fatalf("heap %d MiB for a 1 GiB corpus: memory is not bounded", ms.HeapSys>>20)
	}
}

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
