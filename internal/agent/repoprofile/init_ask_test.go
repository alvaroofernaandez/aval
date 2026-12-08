package repoprofile

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

type countingApprover int

func (c *countingApprover) Approve(Plan) bool { *c++; return true }

func TestApplyAsksOnlyWhenThereIsAFileToWrite(t *testing.T) {
	dir := goRepo(t)
	first, _ := Propose(dir)
	if _, err := Apply(dir, first, approver(true)); err != nil {
		t.Fatal(err)
	}
	w(t, filepath.Join(dir, "CLAUDE.md"), "# mine\n")
	patchOnly, _ := Propose(dir)
	asked := countingApprover(0)
	if _, err := Apply(dir, patchOnly, &asked); err != nil || asked != 0 {
		t.Errorf("a patch-only plan asked %d times, err %v", asked, err)
	}
}

// BenchmarkPropose is the 500 ms budget of `aval init`: detection and proposal
// over a repository of 2000 source files.
func BenchmarkPropose(b *testing.B) {
	dir := b.TempDir()
	for i := 0; i < 2000; i++ {
		d := filepath.Join(dir, "pkg", "p"+strconv.Itoa(i%40))
		if err := os.MkdirAll(d, 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "f"+strconv.Itoa(i)+".go"), []byte("package p\n"), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	for f, body := range map[string]string{"go.mod": "module x\n", ".env": ""} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(body), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Propose(dir); err != nil {
			b.Fatal(err)
		}
	}
}
