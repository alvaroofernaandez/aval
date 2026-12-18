//go:build unix

package api_test

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	corerun "github.com/alvaroofernaandez/aval/internal/core/run"
)

func writeAt(t *testing.T, path, body string, mod time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func TestDecksLsMarksAStaleSpecAndSortsByName(t *testing.T) {
	r := repo(t)
	dir := filepath.Join(r, "docs", "decks")
	base := time.Now().Add(-time.Hour).Truncate(time.Second)
	writeAt(t, filepath.Join(dir, "b.deck.json"), "{}", base)
	writeAt(t, filepath.Join(dir, "a.deck.json"), "{}", base)
	writeAt(t, filepath.Join(dir, "a.pdf"), "%PDF", base.Add(time.Minute))
	c := dial(t, start(t, api.Options{}))

	var got []api.DeckInfo
	if err := c.Call("decks.ls", api.DecksLsParams{Cwd: r}, &got); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(dir, "a.pdf")
	want := []api.DeckInfo{
		{Name: "a", Spec: filepath.Join(dir, "a.deck.json"), PDF: &pdf, Built: base.Add(time.Minute).UTC().Format(time.RFC3339)},
		{Name: "b", Spec: filepath.Join(dir, "b.deck.json")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decks.ls = %+v, want %+v", got, want)
	}

	writeAt(t, filepath.Join(dir, "a.deck.json"), "{}", base.Add(time.Hour))
	if err := c.Call("decks.ls", api.DecksLsParams{Cwd: r}, &got); err != nil || !got[0].Stale {
		t.Errorf("after touching the spec: %+v (%v), want a stale", got, err)
	}
}

func TestDecksLsWithoutSpecsIsAnEmptyList(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	var got []api.DeckInfo
	if err := c.Call("decks.ls", api.DecksLsParams{Cwd: repo(t)}, &got); err != nil || got == nil || len(got) != 0 {
		t.Errorf("decks.ls = %#v (%v), want []", got, err)
	}
}

func TestDecksLsScansTheInjectedDirsToo(t *testing.T) {
	r := repo(t)
	home := t.TempDir()
	writeAt(t, filepath.Join(home, "x.deck.json"), "{}", time.Now())
	var asked string
	c := dial(t, start(t, api.Options{DeckDirs: func(root string) []string {
		asked = root
		return []string{filepath.Join(root, "docs", "decks"), home}
	}}))
	var got []api.DeckInfo
	if err := c.Call("decks.ls", api.DecksLsParams{Cwd: r}, &got); err != nil || len(got) != 1 || got[0].Name != "x" {
		t.Errorf("decks.ls = %+v (%v), want x", got, err)
	}
	if asked != r {
		t.Errorf("DeckDirs got root %q, want %q", asked, r)
	}
}

func TestDecksLsAndPlanLsOutsideARepoAreBadRequests(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	for _, m := range []string{"decks.ls", "plan.ls"} {
		err := c.Call(m, api.DecksLsParams{Cwd: t.TempDir()}, nil)
		if !errors.Is(err, api.ErrBadRequest) {
			t.Errorf("%s outside a repo = %v, want bad_request", m, err)
		}
	}
}

func TestPlanLsReadsItemsLikeRunItems(t *testing.T) {
	r := repo(t)
	src := "# x\n- [x] **T1 name**: text\n  more\n- [ ] T2 text\n"
	writeAt(t, filepath.Join(r, "odd", "tasks", "x.md"), src, time.Now())
	writeAt(t, filepath.Join(r, "odd", "tasks", "notes.txt"), "- [ ] T9 no\n", time.Now())
	c := dial(t, start(t, api.Options{}))

	var got []api.PlanInfo
	if err := c.Call("plan.ls", api.PlanLsParams{Cwd: r}, &got); err != nil {
		t.Fatal(err)
	}
	var items []api.PlanItem
	for _, it := range corerun.Items(src) {
		items = append(items, api.PlanItem{ID: it.ID, Done: it.Done, Text: it.Text})
	}
	want := []api.PlanInfo{{File: "odd/tasks/x.md", Items: items, Deck: api.PlanDeck{State: "none"}}}
	if !reflect.DeepEqual(got, want) || !got[0].Items[0].Done || got[0].Items[1].Done {
		t.Errorf("plan.ls = %+v, want %+v", got, want)
	}
}

func TestPlanLsWithoutPlansIsAnEmptyList(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	var got []api.PlanInfo
	if err := c.Call("plan.ls", api.PlanLsParams{Cwd: repo(t)}, &got); err != nil || got == nil || len(got) != 0 {
		t.Errorf("plan.ls = %#v (%v), want []", got, err)
	}
}

const deckSpec = `{"title": "T", "slides": [
  {"layout": "cover", "eyebrow": "e", "title": "Cover", "lede": "l", "note": "say"},
  {"layout": "cards", "title": "Cards", "items": [{"title": "a", "text": "x", "tone": "warn"}, {"title": "b", "tag": "t"}]}
]}`

func TestDecksGetReturnsTheSlidesOfTheSpec(t *testing.T) {
	r := repo(t)
	dir := filepath.Join(r, "docs", "decks")
	writeAt(t, filepath.Join(dir, "a.deck.json"), deckSpec, time.Now())
	c := dial(t, start(t, api.Options{}))

	var got api.DeckDetail
	if err := c.Call("decks.get", api.DecksGetParams{Cwd: r, Name: "a"}, &got); err != nil {
		t.Fatal(err)
	}
	want := api.DeckDetail{
		DeckInfo: api.DeckInfo{Name: "a", Spec: filepath.Join(dir, "a.deck.json")},
		Slides: []api.DeckSlide{
			{Layout: "cover", Eyebrow: "e", Title: "Cover", Lede: "l"},
			{Layout: "cards", Title: "Cards", Items: []api.DeckItem{{Title: "a", Text: "x", Tone: "warn"}, {Title: "b", Tag: "t"}}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decks.get = %+v, want %+v", got, want)
	}
}

func TestDecksGetRefusesUnknownAndPathNames(t *testing.T) {
	r := repo(t)
	writeAt(t, filepath.Join(r, "docs", "decks", "a.deck.json"), deckSpec, time.Now())
	c := dial(t, start(t, api.Options{}))
	if err := c.Call("decks.get", api.DecksGetParams{Cwd: r, Name: "nope"}, nil); !errors.Is(err, api.ErrNotFound) {
		t.Errorf("unknown name = %v, want not_found", err)
	}
	for _, name := range []string{"", "../a", "docs/a", "."} {
		if err := c.Call("decks.get", api.DecksGetParams{Cwd: r, Name: name}, nil); !errors.Is(err, api.ErrBadRequest) {
			t.Errorf("name %q = %v, want bad_request", name, err)
		}
	}
}

func TestDecksGetAnInvalidSpecIsABadRequest(t *testing.T) {
	r := repo(t)
	writeAt(t, filepath.Join(r, "docs", "decks", "a.deck.json"), deckSpec, time.Now())
	invalid := errors.New("slide 1 must be a cover")
	c := dial(t, start(t, api.Options{DeckSpec: func(io.Reader) ([]api.DeckSlide, error) { return nil, invalid }}))
	if err := c.Call("decks.get", api.DecksGetParams{Cwd: r, Name: "a"}, nil); !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("invalid spec = %v, want bad_request", err)
	}
}

func TestPlanLsReportsTheDeckStateOfEachPlan(t *testing.T) {
	r := repo(t)
	base := time.Now().Add(-time.Hour).Truncate(time.Second)
	plan := filepath.Join(r, "odd", "tasks", "x.md")
	writeAt(t, plan, "- [ ] T1 a\n", base)
	c := dial(t, start(t, api.Options{}))
	deck := func() api.PlanDeck {
		t.Helper()
		var got []api.PlanInfo
		if err := c.Call("plan.ls", api.PlanLsParams{Cwd: r}, &got); err != nil || len(got) != 1 {
			t.Fatalf("plan.ls = %+v (%v)", got, err)
		}
		return got[0].Deck
	}

	if got := deck(); !reflect.DeepEqual(got, api.PlanDeck{State: "none"}) {
		t.Errorf("without a deck: %+v, want none", got)
	}
	writeAt(t, filepath.Join(r, "docs", "decks", "x.deck.json"), deckSpec, base.Add(time.Minute))
	if got := deck(); !reflect.DeepEqual(got, api.PlanDeck{State: "ok", Slides: 2}) {
		t.Errorf("with a newer spec: %+v, want ok with 2 slides", got)
	}
	writeAt(t, plan, "- [ ] T1 a\n", base.Add(time.Hour))
	if got := deck(); !reflect.DeepEqual(got, api.PlanDeck{State: "stale", Slides: 2}) {
		t.Errorf("after touching the plan: %+v, want stale", got)
	}
}

func TestDecksCheckReturnsEachProblemWithItsSlide(t *testing.T) {
	r := repo(t)
	writeAt(t, filepath.Join(r, "docs", "decks", "a.deck.json"), deckSpec, time.Now())
	problems := []api.DeckProblem{{Slide: 2, Text: "slide 2: the title is too long"}}
	check := func(io.Reader) []api.DeckProblem { return problems }
	c := dial(t, start(t, api.Options{DeckCheck: check}))

	var got api.DeckCheck
	if err := c.Call("decks.check", api.DecksGetParams{Cwd: r, Name: "a"}, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Problems, problems) {
		t.Fatalf("decks.check = %+v, want %+v", got.Problems, problems)
	}

	problems = nil
	var raw json.RawMessage
	if err := c.Call("decks.check", api.DecksGetParams{Cwd: r, Name: "a"}, &raw); err != nil || string(raw) != `{"problems":[]}` {
		t.Fatalf("a valid spec = %s (%v), want {\"problems\":[]}", raw, err)
	}
}

func TestDecksCheckRefusesUnknownAndPathNames(t *testing.T) {
	r := repo(t)
	writeAt(t, filepath.Join(r, "docs", "decks", "a.deck.json"), deckSpec, time.Now())
	c := dial(t, start(t, api.Options{DeckCheck: func(io.Reader) []api.DeckProblem { return nil }}))
	if err := c.Call("decks.check", api.DecksGetParams{Cwd: r, Name: "nope"}, nil); !errors.Is(err, api.ErrNotFound) {
		t.Errorf("unknown name = %v, want not_found", err)
	}
	for _, name := range []string{"", "../a", "docs/a", "."} {
		if err := c.Call("decks.check", api.DecksGetParams{Cwd: r, Name: name}, nil); !errors.Is(err, api.ErrBadRequest) {
			t.Errorf("name %q = %v, want bad_request", name, err)
		}
	}
}
