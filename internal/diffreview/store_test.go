package diffreview

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func mustAdd(t *testing.T, s *Store, key string, c Comment) Comment {
	t.Helper()
	got, err := s.Add(key, c)
	if err != nil {
		t.Fatalf("Add(%+v): %v", c, err)
	}
	return got
}

func texts(cs []Comment) []string {
	out := []string{}
	for _, c := range cs {
		out = append(out, c.Text)
	}
	return out
}

func TestStoreAddEditRemove(t *testing.T) {
	s := NewStore(t.TempDir())
	k := StoreKey("", "/r", "main")
	a := mustAdd(t, s, k, Comment{Path: "a.go", Side: "new", Line: 3, Code: "x()", Text: "first"})
	b := mustAdd(t, s, k, Comment{Path: "a.go", Side: "old", Line: 2, Code: "y()", Text: "second"})
	if a.ID == "" || a.ID == b.ID || a.Key != "a.go:new:3" || b.Key != "a.go:old:2" {
		t.Fatalf("ids and keys = %+v, %+v", a, b)
	}
	if got, err := s.Edit(k, a.ID, "changed"); err != nil || got.Text != "changed" || got.Line != 3 {
		t.Fatalf("Edit = %+v, %v", got, err)
	}
	if got, _ := s.List(k); !reflect.DeepEqual(texts(got), []string{"changed", "second"}) {
		t.Errorf("List = %v", texts(got))
	}
	if err := s.Remove(k, a.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.List(k); !reflect.DeepEqual(texts(got), []string{"second"}) {
		t.Errorf("List after Remove = %v", texts(got))
	}
}

func TestStoreUnknownComment(t *testing.T) {
	s := NewStore(t.TempDir())
	k := StoreKey("", "/r", "main")
	mustAdd(t, s, k, Comment{Path: "a", Side: "new", Line: 1, Text: "t"})
	if _, err := s.Edit(k, "nope", "x"); !errors.Is(err, ErrNoComment) {
		t.Errorf("Edit unknown = %v, want ErrNoComment", err)
	}
	if err := s.Remove(k, "nope"); !errors.Is(err, ErrNoComment) {
		t.Errorf("Remove unknown = %v, want ErrNoComment", err)
	}
}

func TestStoreRefusesInvalidComments(t *testing.T) {
	s := NewStore(t.TempDir())
	k := StoreKey("", "/r", "main")
	for name, c := range map[string]Comment{
		"no path":    {Side: "new", Line: 1, Text: "t"},
		"bad side":   {Path: "a", Side: "left", Line: 1, Text: "t"},
		"line zero":  {Path: "a", Side: "new", Line: 0, Text: "t"},
		"blank text": {Path: "a", Side: "new", Line: 1, Text: " \n"},
	} {
		if _, err := s.Add(k, c); !errors.Is(err, ErrInvalid) {
			t.Errorf("Add with %s = %v, want ErrInvalid", name, err)
		}
	}
	good := mustAdd(t, s, k, Comment{Path: "a", Side: "new", Line: 1, Text: "t"})
	if _, err := s.Edit(k, good.ID, "  "); !errors.Is(err, ErrInvalid) {
		t.Errorf("Edit to blank = %v, want ErrInvalid", err)
	}
}

func TestStoreSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	k := StoreKey("", "/r", "main")
	mustAdd(t, NewStore(dir), k, Comment{Path: "a", Side: "new", Line: 1, Text: "kept"})
	got, err := NewStore(dir).List(k)
	if err != nil || !reflect.DeepEqual(texts(got), []string{"kept"}) {
		t.Errorf("List from a new store = %v, %v", texts(got), err)
	}
}

func TestStoreIsIsolatedByMachineRepoAndBranch(t *testing.T) {
	s := NewStore(t.TempDir())
	keys := []string{StoreKey("", "/r", "main"), StoreKey("vps", "/r", "main"), StoreKey("", "/other", "main"), StoreKey("", "/r", "dev")}
	for i, k := range keys {
		mustAdd(t, s, k, Comment{Path: "a", Side: "new", Line: 1, Text: string(rune('a' + i))})
	}
	for i, k := range keys {
		if got, _ := s.List(k); !reflect.DeepEqual(texts(got), []string{string(rune('a' + i))}) {
			t.Errorf("List(%s) = %v", k, texts(got))
		}
	}
}

func TestStoreListOfAnEmptyKey(t *testing.T) {
	got, err := NewStore(filepath.Join(t.TempDir(), "missing")).List("k")
	if err != nil || len(got) != 0 {
		t.Errorf("List = %v, %v; want none", got, err)
	}
}
