package history

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"
	"testing/fstest"
	"time"
)

// maskGH stands in for the injected redactor: it hides a ghp_ token.
func maskGH(s string) string {
	return regexp.MustCompile(`ghp_[A-Za-z0-9]{30,}`).ReplaceAllString(s, "[redacted]")
}

func TestUpdateKeepsASecretOutOfTheIndexAndTheResults(t *testing.T) {
	const token = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	fsys := fstest.MapFS{"-w-app/s.jsonl": {Data: []byte(tline("2026-12-01T10:00:00Z", "/w/app", "deploy with "+token+" to staging"))}}
	path := filepath.Join(t.TempDir(), "history.idx")
	idx, _, err := Update([]Root{{Name: "r", FS: fsys}}, path, maskGH)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("abcdefghijklmnop")) {
		t.Errorf("the index file holds the token: %s", b)
	}
	for _, q := range []string{"deploy", token} {
		out, _ := json.Marshal(Search(idx, Query{Text: q}))
		if bytes.Contains(out, []byte("abcdefghijklmnop")) {
			t.Errorf("%q: search output holds the token: %s", q, out)
		}
	}
	if len(Search(idx, Query{Text: "staging"})) != 1 {
		t.Error("the rest of the prompt is still searchable")
	}
}

func TestUpdateCreatesTheIndexAndSurvivesItsDeletion(t *testing.T) {
	roots := []Root{{Name: "r", FS: corpus()}}
	path := filepath.Join(t.TempDir(), "aval", "history.idx")
	idx, st, err := Update(roots, path, nil)
	if err != nil || st.Scanned != 3 || len(idx.Sessions) != 3 {
		t.Fatalf("first: err=%v stats=%+v sessions=%d", err, st, len(idx.Sessions))
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("index not written: %v", err)
	}
	if got := Load(path); len(got.Sessions) != 3 {
		t.Errorf("loaded %d sessions", len(got.Sessions))
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	idx, st, err = Update(roots, path, nil)
	if err != nil || st.Scanned != 3 || len(idx.Sessions) != 3 {
		t.Errorf("after deletion: err=%v stats=%+v sessions=%d", err, st, len(idx.Sessions))
	}
}

func TestUpdateRebuildsACorruptIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.idx")
	if err := os.WriteFile(path, []byte(`{"version":1,"sessions":[{"key":`), 0o600); err != nil {
		t.Fatal(err)
	}
	idx, st, err := Update([]Root{{Name: "r", FS: corpus()}}, path, nil)
	if err != nil || st.Scanned != 3 || len(idx.Sessions) != 3 {
		t.Errorf("err=%v stats=%+v sessions=%d", err, st, len(idx.Sessions))
	}
}

func TestUpdateLeavesAnUnchangedIndexUntouched(t *testing.T) {
	roots := []Root{{Name: "r", FS: corpus()}}
	path := filepath.Join(t.TempDir(), "history.idx")
	if _, _, err := Update(roots, path, nil); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if _, st, err := Update(roots, path, nil); err != nil || st.Scanned != 0 || st.Kept != 3 {
		t.Fatalf("err=%v stats=%+v", err, st)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Errorf("an unchanged index was rewritten: %v", info.ModTime())
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("index mode %v, want 0600", info.Mode().Perm())
	}
}
