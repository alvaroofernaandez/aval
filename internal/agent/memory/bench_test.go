package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The issue's budget: search and context in under 1 s offline with 10,000
// observations.
const (
	benchSize   = 10000
	searchLimit = time.Second
)

func fill(s Store, n int) error {
	for i := range n {
		_, err := s.Save(context.Background(), Observation{
			Project: "bench", Type: "decision", Title: fmt.Sprintf("Decision %d about topic%d", i, i%50),
			Content: fmt.Sprintf("We chose option %d because of reason%d and constraint %d", i, i%97, i%13),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func BenchmarkMemorySearch10k(b *testing.B) {
	m := &Memory{}
	if err := fill(m, benchSize); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		if got, _ := m.Search(context.Background(), Query{Text: "reason42 constraint", Project: "bench", Limit: 10}); len(got) == 0 {
			b.Fatal("no result")
		}
	}
}

// seedEngram fills a throwaway Engram store with n observations in one
// `engram import`, since n CLI saves would take minutes.
func seedEngram(tb testing.TB, dir string, n int) {
	tb.Helper()
	type rec map[string]any
	var obs []rec
	for i := range n {
		obs = append(obs, rec{
			"id": i + 1, "sync_id": fmt.Sprintf("obs-bench%06d", i), "session_id": "bench", "type": "decision",
			"title":   fmt.Sprintf("Decision %d about topic%d", i, i%50),
			"content": fmt.Sprintf("We chose option %d because of reason%d and constraint %d", i, i%97, i%13),
			"project": "bench", "scope": "project", "revision_count": 1, "duplicate_count": 1,
			"created_at": "2026-12-01 10:00:00", "updated_at": "2026-12-01 10:00:00", "last_seen_at": "2026-12-01 10:00:00",
		})
	}
	doc := rec{"version": "0.2.0", "exported_at": "2026-12-01 10:00:00", "observations": obs,
		"sessions": []rec{{"id": "bench", "project": "bench", "directory": dir, "started_at": "2026-12-01 10:00:00"}}}
	raw, err := json.Marshal(doc)
	if err != nil {
		tb.Fatal(err)
	}
	file := filepath.Join(dir, "seed.json")
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		tb.Fatal(err)
	}
	cmd := exec.Command("engram", "import", file)
	cmd.Env = append(os.Environ(), "ENGRAM_DATA_DIR="+dir)
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), fmt.Sprint(n)) {
		tb.Fatalf("seeding engram: %v: %s", err, out)
	}
}

// engramBench measures one call of the real CLI over 10,000 observations and
// fails the benchmark when it passes the budget. Skipped without engram.
func engramBench(b *testing.B, call func(*Engram) error) {
	if _, err := exec.LookPath("engram"); err != nil {
		b.Skip("engram is not installed")
	}
	dir := b.TempDir()
	seedEngram(b, dir, benchSize)
	e := NewEngram(dir)
	b.ResetTimer()
	for range b.N {
		start := time.Now()
		if err := call(e); err != nil {
			b.Fatal(err)
		}
		if d := time.Since(start); d > searchLimit {
			b.Fatalf("one call took %v, budget %v", d, searchLimit)
		}
	}
}

func BenchmarkEngramSearch10k(b *testing.B) {
	engramBench(b, func(e *Engram) error {
		got, err := e.Search(context.Background(), Query{Text: "reason42 constraint", Project: "bench", Limit: 10})
		if err == nil && len(got) == 0 {
			err = fmt.Errorf("no result")
		}
		return err
	})
}

func BenchmarkEngramContext10k(b *testing.B) {
	engramBench(b, func(e *Engram) error {
		_, err := e.Context(context.Background(), "bench")
		return err
	})
}
