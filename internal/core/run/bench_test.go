package run

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// BenchmarkStart is `aval run` up to the agent being started, on a real
// repository and a fake core. The issue's budget is under 2 s.
func BenchmarkStart(b *testing.B) {
	repo := b.TempDir()
	gitIn(b, repo, "init", "-q", "-b", "main")
	path := filepath.Join(repo, "p.md")
	if err := os.WriteFile(path, []byte(plan), 0o644); err != nil {
		b.Fatal(err)
	}
	gitIn(b, repo, "add", ".")
	gitIn(b, repo, "commit", "-q", "-m", "init")
	r := &Runner{Store: Store{b.TempDir()}, Worktrees: Git{Dir: repo}, Agents: &fakeAgents{}, Notifier: &spy{}, Agent: []string{"claude"}}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		src := fmt.Sprintf("- [ ] T%d item\n", i+1)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			b.Fatal(err)
		}
		if _, err := r.Start(path, ""); err != nil {
			b.Fatal(err)
		}
	}
}
