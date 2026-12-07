package diffreview

import (
	"fmt"
	"strings"
	"testing"
)

// bigDiff is a diff of about n lines: files of 4 hunks, each hunk with
// context, a removed and added line, and a tab-indented line.
func bigDiff(n int) string {
	var b strings.Builder
	lines := 0
	for f := 0; lines < n; f++ {
		fmt.Fprintf(&b, "diff --git a/src/f%d.go b/src/f%d.go\nindex 111..222 100644\n--- a/src/f%d.go\n+++ b/src/f%d.go\n", f, f, f, f)
		lines += 4
		for h := 0; h < 4 && lines < n; h++ {
			fmt.Fprintf(&b, "@@ -%d,6 +%d,6 @@ func f()\n", h*10+1, h*10+1)
			b.WriteString(" context one\n context two\n-\told := call(a, b)\n+\tnew := call(a, b, c)\n context three\n context four\n")
			lines += 7
		}
	}
	return b.String()
}

func BenchmarkParse2000Lines(b *testing.B) {
	text := bigDiff(2000)
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for b.Loop() {
		if len(Parse(text)) == 0 {
			b.Fatal("no files parsed")
		}
	}
}
