package worktree_test

import (
	"fmt"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/worktree"
)

// The budgets of #14: New under 1 s and List under 50 ms on a medium repo.
func BenchmarkNew(b *testing.B) {
	r := repo(b)
	b.ResetTimer()
	for i := range b.N {
		if _, err := worktree.New(r, fmt.Sprintf("t%d", i), ""); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkList(b *testing.B) {
	r := repo(b)
	for i := range 10 {
		if _, err := worktree.New(r, fmt.Sprintf("t%d", i), ""); err != nil {
			b.Fatal(err)
		}
	}
	b.ResetTimer()
	for range b.N {
		if _, err := worktree.List(r); err != nil {
			b.Fatal(err)
		}
	}
}
