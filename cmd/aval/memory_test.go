package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/agent/memory"
)

// runMemoryIn runs `aval memory` on store (nil is the real Engram, which these
// tests never use: they would write to the owner's memory).
func runMemoryIn(t *testing.T, store memory.Store, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &out, env: func(string) string { return "" }, memory: store}
	err := runMemory(args, c)
	return out.String(), err
}

func TestMemorySaveThenSearch(t *testing.T) {
	s := &memory.Memory{}
	if out, err := runMemoryIn(t, s, "save", "Pick sqlite", "FTS5 is fast", "--type", "decision", "--project", "p1", "--topic", "db/choice"); err != nil || !strings.Contains(out, "#1") {
		t.Fatalf("save = %q, %v; want the new id", out, err)
	}
	out, err := runMemoryIn(t, s, "search", "fast", "--project", "p1", "--type", "decision")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"#1", "decision", "Pick sqlite", "FTS5 is fast"} {
		if !strings.Contains(out, want) {
			t.Errorf("search output %q misses %q", out, want)
		}
	}
	all, _ := s.Export(t.Context(), "p1")
	if len(all) != 1 || all[0].TopicKey != "db/choice" {
		t.Fatalf("stored = %+v, want the topic key kept", all)
	}
}

func TestMemorySearchJoinsWordsAndFindsNothingQuietly(t *testing.T) {
	s := &memory.Memory{}
	runMemoryIn(t, s, "save", "Cache", "five minutes of ttl")
	if out, _ := runMemoryIn(t, s, "search", "five", "ttl"); !strings.Contains(out, "Cache") {
		t.Fatalf("a two word search found %q", out)
	}
	if out, err := runMemoryIn(t, s, "search", "zebra"); err != nil || strings.Contains(out, "Cache") {
		t.Fatalf("no match = %q, %v", out, err)
	}
}

func TestMemorySummaryAndContext(t *testing.T) {
	s := &memory.Memory{}
	if _, err := runMemoryIn(t, s, "summary", "shipped the port", "--project", "p1"); err != nil {
		t.Fatal(err)
	}
	if out, _ := runMemoryIn(t, s, "search", "shipped", "--type", memory.TypeSummary); !strings.Contains(out, "shipped the port") {
		t.Fatalf("summary not found: %q", out)
	}
	if out, err := runMemoryIn(t, s, "context", "p1"); err != nil || !strings.Contains(out, "shipped the port") {
		t.Fatalf("context = %q, %v", out, err)
	}
}

func TestMemoryExportImportMovesBetweenStores(t *testing.T) {
	src, dst := &memory.Memory{}, &memory.Memory{}
	runMemoryIn(t, src, "save", "One", "first", "--project", "p1")
	runMemoryIn(t, src, "save", "Two", "second", "--project", "p2")
	file := filepath.Join(t.TempDir(), "mem.jsonl")
	if _, err := runMemoryIn(t, src, "export", file); err != nil {
		t.Fatal(err)
	}
	if out, err := runMemoryIn(t, dst, "import", file); err != nil || !strings.Contains(out, "2") {
		t.Fatalf("import = %q, %v; want it to report 2", out, err)
	}
	if out, _ := runMemoryIn(t, dst, "import", file); !strings.Contains(out, "0") {
		t.Fatalf("second import = %q, want 0 added", out)
	}
	sc, sh := memory.Digest(mustExport(t, src))
	dc, dh := memory.Digest(mustExport(t, dst))
	if sc != 2 || sc != dc || sh != dh {
		t.Fatalf("digests differ: %d %s vs %d %s", sc, sh, dc, dh)
	}
}

func TestMemoryExportToStdoutIsJSONL(t *testing.T) {
	s := &memory.Memory{}
	runMemoryIn(t, s, "save", "One", "first", "--project", "p1")
	out, err := runMemoryIn(t, s, "export", "--project", "p1")
	if err != nil {
		t.Fatal(err)
	}
	got, err := memory.ReadJSONL(strings.NewReader(out))
	if err != nil || len(got) != 1 || got[0].Title != "One" {
		t.Fatalf("stdout export = %q parsed as %+v, %v", out, got, err)
	}
}

func TestMemoryBadInvocationsAreUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"frobnicate"},
		{"save", "only a title"},
		{"search"},
		{"summary"},
		{"save", "t", "c", "--type"},
		{"import"},
	} {
		_, err := runMemoryIn(t, &memory.Memory{}, args...)
		var u *usageError
		if !errors.As(err, &u) {
			t.Errorf("%v: error = %v, want a usage error", args, err)
		}
	}
}

func TestMemoryImportRejectsAForeignFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "x.jsonl")
	if err := os.WriteFile(file, []byte("not a memory export\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runMemoryIn(t, &memory.Memory{}, "import", file); !errors.Is(err, memory.ErrSchema) {
		t.Fatalf("error = %v, want ErrSchema", err)
	}
}

func TestMemoryWithoutEngramIsUnavailable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := runMemoryIn(t, nil, "search", "x"); !errors.Is(err, memory.ErrUnavailable) {
		t.Fatalf("error = %v, want ErrUnavailable", err)
	}
}

func mustExport(t *testing.T, s memory.Store) []memory.Observation {
	t.Helper()
	all, err := s.Export(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	return all
}
