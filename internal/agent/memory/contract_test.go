package memory

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// RunStoreContract is the behaviour every adapter must share. Each adapter's
// test calls it with a factory that returns a fresh, empty, isolated store.
func RunStoreContract(t *testing.T, fresh func(t *testing.T) Store) {
	ctx := context.Background()
	obs := func(project, title, content, topic string) Observation {
		return Observation{Project: project, Type: "decision", Title: title, Content: content, TopicKey: topic}
	}

	t.Run("save then search returns the observation", func(t *testing.T) {
		s := fresh(t)
		saved, err := s.Save(ctx, obs("p1", "Pick sqlite", "FTS5 answers in milliseconds", ""))
		if err != nil {
			t.Fatal(err)
		}
		if saved.ID == "" {
			t.Fatal("Save returned an observation without an ID")
		}
		got, err := s.Search(ctx, Query{Text: "milliseconds", Project: "p1"})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Title != "Pick sqlite" || got[0].Content != "FTS5 answers in milliseconds" || got[0].ID != saved.ID {
			t.Fatalf("Search = %+v, want the saved observation %q", got, saved.ID)
		}
	})

	t.Run("search without a match is empty and not an error", func(t *testing.T) {
		s := fresh(t)
		if _, err := s.Save(ctx, obs("p1", "Alpha", "first note", "")); err != nil {
			t.Fatal(err)
		}
		got, err := s.Search(ctx, Query{Text: "zebra", Project: "p1"})
		if err != nil || len(got) != 0 {
			t.Fatalf("Search = %v, %v; want no results and no error", got, err)
		}
	})

	t.Run("search without text is ErrEmpty", func(t *testing.T) {
		if _, err := fresh(t).Search(ctx, Query{Project: "p1"}); !errors.Is(err, ErrEmpty) {
			t.Fatalf("Search error = %v, want ErrEmpty", err)
		}
	})

	t.Run("search is scoped to the project and the type", func(t *testing.T) {
		s := fresh(t)
		for _, o := range []Observation{obs("p1", "Shared word", "banana one", ""), obs("p2", "Shared word", "banana two", "")} {
			if _, err := s.Save(ctx, o); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.SessionSummary(ctx, "p1", "banana summary"); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.Search(ctx, Query{Text: "banana", Project: "p2"}); len(got) != 1 || got[0].Content != "banana two" {
			t.Fatalf("project filter: %+v", got)
		}
		if got, _ := s.Search(ctx, Query{Text: "banana", Project: "p1", Type: "decision"}); len(got) != 1 || got[0].Content != "banana one" {
			t.Fatalf("type filter: %+v", got)
		}
	})

	t.Run("the same topic key updates instead of adding", func(t *testing.T) {
		s := fresh(t)
		first, err := s.Save(ctx, obs("p1", "Cache policy", "keep it five minutes", "cache/policy"))
		if err != nil {
			t.Fatal(err)
		}
		second, err := s.Save(ctx, obs("p1", "Cache policy", "keep it one hour", "cache/policy"))
		if err != nil {
			t.Fatal(err)
		}
		if second.ID != first.ID {
			t.Fatalf("second save got ID %q, want the first %q", second.ID, first.ID)
		}
		all, err := s.Export(ctx, "p1")
		if err != nil {
			t.Fatal(err)
		}
		if len(all) != 1 || all[0].Content != "keep it one hour" || all[0].TopicKey != "cache/policy" {
			t.Fatalf("Export = %+v, want one updated observation", all)
		}
	})

	t.Run("a topic key is per project", func(t *testing.T) {
		s := fresh(t)
		a, _ := s.Save(ctx, obs("p1", "Same topic", "in p1", "t/k"))
		b, err := s.Save(ctx, obs("p2", "Same topic", "in p2", "t/k"))
		if err != nil {
			t.Fatal(err)
		}
		if a.ID == b.ID {
			t.Fatalf("topic key crossed projects: both are %q", a.ID)
		}
	})

	t.Run("context shows what was saved", func(t *testing.T) {
		s := fresh(t)
		if _, err := s.Save(ctx, obs("p1", "Remember the milk", "two litres", "")); err != nil {
			t.Fatal(err)
		}
		out, err := s.Context(ctx, "p1")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "Remember the milk") {
			t.Fatalf("Context = %q, want it to mention the saved title", out)
		}
	})

	t.Run("a session summary is searchable by its type", func(t *testing.T) {
		s := fresh(t)
		saved, err := s.SessionSummary(ctx, "p1", "shipped the port")
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.Search(ctx, Query{Text: "shipped", Project: "p1", Type: TypeSummary})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].ID != saved.ID || got[0].Type != TypeSummary {
			t.Fatalf("Search = %+v, want the summary %q", got, saved.ID)
		}
	})

	t.Run("a save without title or content is ErrEmpty", func(t *testing.T) {
		s := fresh(t)
		for _, o := range []Observation{obs("p1", "", "body", ""), obs("p1", "title", "", "")} {
			if _, err := s.Save(ctx, o); !errors.Is(err, ErrEmpty) {
				t.Fatalf("Save(%+v) error = %v, want ErrEmpty", o, err)
			}
		}
		if _, err := s.SessionSummary(ctx, "p1", ""); !errors.Is(err, ErrEmpty) {
			t.Fatalf("SessionSummary(\"\") error = %v, want ErrEmpty", err)
		}
	})

	t.Run("export of an empty project is empty", func(t *testing.T) {
		s := fresh(t)
		all, err := s.Export(ctx, "nothing")
		if err != nil || len(all) != 0 {
			t.Fatalf("Export = %v, %v; want empty", all, err)
		}
	})
}
