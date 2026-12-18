//go:build unix

package api_test

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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

// deckSteps are the deck.progress events sub gets within d, up to done.
func deckSteps(sub *wire, d time.Duration) []api.Event {
	var got []api.Event
	deadline := time.Now().Add(d)
	for {
		e, _, err := sub.read(time.Until(deadline))
		if err != nil {
			return got
		}
		if e.Event == api.EvDeck {
			got = append(got, e)
			if e.Step == "done" {
				return got
			}
		}
	}
}

func TestDecksBuildWritesThePDFAndReportsEachStep(t *testing.T) {
	r := repo(t)
	dir := filepath.Join(r, "docs", "decks")
	writeAt(t, filepath.Join(dir, "a.deck.json"), deckSpec, time.Now())
	build := func(spec, pdf string, step func(string)) ([]api.DeckProblem, error) {
		if spec != filepath.Join(dir, "a.deck.json") {
			return nil, errors.New("wrong spec " + spec)
		}
		for _, s := range []string{"validate", "render", "layout", "print"} {
			step(s)
		}
		return nil, os.WriteFile(pdf, []byte("%PDF"), 0o644)
	}
	sock := start(t, api.Options{DeckBuild: build})
	sub := dialWire(t, sock)
	if err := sub.call("subscribe", api.SubscribeParams{}); err != nil {
		t.Fatal(err)
	}
	c := dial(t, sock)

	var got api.DeckBuilt
	if err := c.Call("decks.build", api.DecksGetParams{Cwd: r, Name: "a"}, &got); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(dir, "a.pdf")
	if got.PDF != pdf {
		t.Errorf("decks.build = %+v, want pdf %s", got, pdf)
	}
	var steps []string
	events := deckSteps(sub, 3*time.Second)
	for _, e := range events {
		if e.Name != "a" {
			t.Errorf("deck.progress name = %q, want a", e.Name)
		}
		steps = append(steps, e.Step)
	}
	if want := []string{"validate", "render", "layout", "print", "done"}; !slices.Equal(steps, want) {
		t.Fatalf("deck.progress steps = %v, want %v", steps, want)
	}
	if last := events[len(events)-1]; last.PDF != pdf {
		t.Errorf("done pdf = %q, want %s", last.PDF, pdf)
	}
}

func TestDecksBuildFailingTheSpecIsABadRequestWithItsProblems(t *testing.T) {
	r := repo(t)
	writeAt(t, filepath.Join(r, "docs", "decks", "a.deck.json"), deckSpec, time.Now())
	problems := []api.DeckProblem{{Slide: 3, Text: "slide 3 overflows its margins"}}
	build := func(string, string, func(string)) ([]api.DeckProblem, error) { return problems, nil }
	c := dial(t, start(t, api.Options{DeckBuild: build}))

	err := c.Call("decks.build", api.DecksGetParams{Cwd: r, Name: "a"}, nil)
	var ae *api.Error
	if !errors.Is(err, api.ErrBadRequest) || !errors.As(err, &ae) {
		t.Fatalf("decks.build = %v, want bad_request", err)
	}
	var data api.DeckCheck
	if err := json.Unmarshal(ae.Data, &data); err != nil || !reflect.DeepEqual(data.Problems, problems) {
		t.Fatalf("error data = %s (%v), want problems %+v", ae.Data, err, problems)
	}
}

func TestDecksBuildOfADeckAlreadyBuildingIsABadRequest(t *testing.T) {
	r := repo(t)
	writeAt(t, filepath.Join(r, "docs", "decks", "a.deck.json"), deckSpec, time.Now())
	started, release := make(chan struct{}, 2), make(chan struct{})
	build := func(string, string, func(string)) ([]api.DeckProblem, error) {
		started <- struct{}{}
		<-release
		return nil, nil
	}
	sock := start(t, api.Options{DeckBuild: build})
	c1, c2 := dial(t, sock), dial(t, sock)
	first := make(chan error, 1)
	go func() { first <- c1.Call("decks.build", api.DecksGetParams{Cwd: r, Name: "a"}, nil) }()
	<-started

	second := make(chan error, 1)
	go func() { second <- c2.Call("decks.build", api.DecksGetParams{Cwd: r, Name: "a"}, nil) }()
	var err error
	select {
	case err = <-second:
	case <-started:
	}
	close(release)
	if err == nil {
		err = <-second
	}
	if !errors.Is(err, api.ErrBadRequest) {
		t.Fatalf("second decks.build = %v, want bad_request", err)
	}
	if err := <-first; err != nil {
		t.Fatalf("first decks.build = %v, want nil", err)
	}
}
