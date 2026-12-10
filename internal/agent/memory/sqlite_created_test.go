package memory

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestSQLiteStampsCreationAndSearchesNewestFirst(t *testing.T) {
	ctx := context.Background()
	s := freshSQLite(t)
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i, title := range []string{"first note", "second note", "third note"} {
		s.now = func() time.Time { return t0.Add(time.Duration(i) * time.Hour) }
		if _, err := s.Save(ctx, Observation{Project: "p", Title: title, Content: "shared words"}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Search(ctx, Query{Text: "shared"})
	if err != nil || len(got) != 3 {
		t.Fatalf("Search = %v, %v; want three hits", got, err)
	}
	for i, wantTitle := range []string{"third note", "second note", "first note"} {
		want := t0.Add(time.Duration(2-i) * time.Hour)
		if got[i].Title != wantTitle || !got[i].CreatedAt.Equal(want) {
			t.Errorf("hit %d = %q at %v, want %q at %v", i, got[i].Title, got[i].CreatedAt, wantTitle, want)
		}
	}
}

func TestSQLiteTopicUpdateKeepsTheCreationTime(t *testing.T) {
	ctx := context.Background()
	s := freshSQLite(t)
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return t0 }
	o := Observation{Project: "p", Title: "plan", Content: "v1", TopicKey: "k"}
	if _, err := s.Save(ctx, o); err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return t0.Add(time.Hour) }
	o.Content = "v2"
	if _, err := s.Save(ctx, o); err != nil {
		t.Fatal(err)
	}
	got, err := s.Search(ctx, Query{Text: "plan"})
	if err != nil || len(got) != 1 || got[0].Content != "v2" || !got[0].CreatedAt.Equal(t0) {
		t.Errorf("Search = %+v, %v; want one v2 hit created at %v", got, err, t0)
	}
}

// A store written before created_at existed opens, keeps its rows with a zero
// CreatedAt, and stamps the rows saved from then on.
func TestSQLiteOpensAStoreWithoutCreatedAt(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "memory.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	old := `CREATE TABLE observations (id INTEGER PRIMARY KEY, project TEXT NOT NULL, type TEXT NOT NULL, scope TEXT NOT NULL, title TEXT NOT NULL, content TEXT NOT NULL, topic_key TEXT NOT NULL DEFAULT '');
		INSERT INTO observations(project, type, scope, title, content) VALUES ('p', 'manual', 'project', 'legacy', 'old words');`
	if _, err := db.Exec(old); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s, err := OpenSQLite(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// The old store had no search index either: index the legacy row.
	if _, err := s.db.Exec(`INSERT INTO observations_fts(observations_fts) VALUES ('rebuild')`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	if _, err := s.Save(ctx, Observation{Project: "p", Title: "fresh", Content: "new words"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Search(ctx, Query{Text: "words"})
	if err != nil || len(got) != 2 {
		t.Fatalf("Search = %v, %v; want two hits", got, err)
	}
	if !got[0].CreatedAt.Equal(now) || !got[1].CreatedAt.IsZero() {
		t.Errorf("created = %v and %v, want %v and zero", got[0].CreatedAt, got[1].CreatedAt, now)
	}
}
