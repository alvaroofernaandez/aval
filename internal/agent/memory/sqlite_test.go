package memory

import (
	"bytes"
	"context"
	"database/sql"
	"os/exec"
	"path/filepath"
	"testing"
)

func freshSQLite(t *testing.T) *SQLite {
	t.Helper()
	s, err := OpenSQLite(filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSQLiteContract(t *testing.T) {
	RunStoreContract(t, func(t *testing.T) Store { return freshSQLite(t) })
}

// The pure Go driver must ship FTS5: no build tag, no cgo.
func TestSQLiteDriverHasFTS5(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "fts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE VIRTUAL TABLE t USING fts5(body)`,
		`INSERT INTO t(body) VALUES ('the quick brown fox')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM t WHERE t MATCH 'quick'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("FTS5 match = %d, %v; want 1", n, err)
	}
}

func TestSQLiteKeepsDataAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.db")
	ctx := context.Background()
	a, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Save(ctx, Observation{Project: "p", Title: "Kept", Content: "after a restart"}); err != nil {
		t.Fatal(err)
	}
	a.Close()
	b, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if got, err := b.Search(ctx, Query{Text: "restart"}); err != nil || len(got) != 1 {
		t.Fatalf("Search after reopen = %v, %v; want 1 result", got, err)
	}
}

func TestSQLiteSearchTextIsNotSQL(t *testing.T) {
	s := freshSQLite(t)
	ctx := context.Background()
	if _, err := s.Save(ctx, Observation{Title: "Quote", Content: `say "hello" and AND OR NOT *`}); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{`"hello`, `AND`, `*`, `hello"; DROP TABLE observations; --`} {
		if _, err := s.Search(ctx, Query{Text: text}); err != nil {
			t.Fatalf("Search(%q) = %v, want no error", text, err)
		}
	}
	if got, _ := s.Search(ctx, Query{Text: "hello"}); len(got) != 1 {
		t.Fatalf("the table is gone or the word is lost: %v", got)
	}
}

// Migration both ways, through the JSONL, against the simulated and the real
// Engram (a temporary data dir, never the owner's store).
func TestMigrationWithSQLiteIsLosslessBothWays(t *testing.T) {
	engrams := map[string]func(t *testing.T) Store{
		"engram fake": func(t *testing.T) Store { e, _ := fakeStore(t); return e },
		"engram live": func(t *testing.T) Store {
			if _, err := exec.LookPath("engram"); err != nil {
				t.Skip("engram is not installed")
			}
			return NewEngram(t.TempDir())
		},
	}
	for name, mk := range engrams {
		for _, dir := range []string{"engram to sqlite", "sqlite to engram"} {
			t.Run(name+" "+dir, func(t *testing.T) {
				ctx := context.Background()
				var src, dst Store
				if dir == "engram to sqlite" {
					src, dst = mk(t), freshSQLite(t)
				} else {
					src, dst = freshSQLite(t), mk(t)
				}
				if _, err := Import(ctx, src, exportOf(t, seeded(t))); err != nil {
					t.Fatal(err)
				}
				want, _ := src.Export(ctx, "")
				var buf bytes.Buffer
				if err := WriteJSONL(&buf, want); err != nil {
					t.Fatal(err)
				}
				obs, err := ReadJSONL(&buf)
				if err != nil {
					t.Fatal(err)
				}
				if added, err := Import(ctx, dst, obs); err != nil || added != len(want) {
					t.Fatalf("Import = %d, %v; want %d", added, err, len(want))
				}
				got, _ := dst.Export(ctx, "")
				wc, wh := Digest(want)
				if gc, gh := Digest(got); wc != gc || wh != gh || wc != 3 {
					t.Fatalf("destination digest %d %s, want %d %s", gc, gh, wc, wh)
				}
				if added, _ := Import(ctx, dst, obs); added != 0 {
					t.Fatalf("a second import added %d", added)
				}
			})
		}
	}
}

func exportOf(t *testing.T, s Store) []Observation {
	t.Helper()
	all, err := s.Export(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	return all
}
