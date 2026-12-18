package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/deck"
)

func fakeDeckDeps(opened *string) deckDeps {
	return deckDeps{
		browser: func() (string, error) { return "/fake/chrome", nil },
		run: func(name string, args ...string) ([]byte, error) {
			for _, a := range args {
				if a == "--dump-dom" {
					return []byte(`<html data-overflow="">`), nil
				}
				if p, ok := strings.CutPrefix(a, "--print-to-pdf="); ok {
					return nil, os.WriteFile(p, []byte("%PDF-1.7"), 0o644)
				}
			}
			return nil, nil
		},
		open: func(p string) error { *opened = p; return nil },
	}
}

const tinySpec = `{"title":"Plan","lang":"es","slides":[{"layout":"cover","title":"Un plan"},{"layout":"closing","title":"Fin"}]}`

func TestRunDeckBuild(t *testing.T) {
	dir := t.TempDir()
	spec := filepath.Join(dir, "work", "plan.json")
	writeFile(t, spec, tinySpec)
	pdf := filepath.Join(dir, "decks", "plan.pdf")

	var opened string
	var out bytes.Buffer
	if err := runDeck([]string{"build", spec, "-o", pdf, "--open"}, &out, fakeDeckDeps(&opened)); err != nil {
		t.Fatalf("build: %v", err)
	}
	if b, err := os.ReadFile(pdf); err != nil || !strings.HasPrefix(string(b), "%PDF") {
		t.Fatalf("no PDF: %v", err)
	}
	// The spec travels with the PDF so the deck can be rebuilt or edited later.
	if b, err := os.ReadFile(filepath.Join(dir, "decks", "plan.deck.json")); err != nil || !strings.Contains(string(b), "Un plan") {
		t.Fatalf("spec not kept beside the PDF: %v", err)
	}
	if opened != pdf {
		t.Errorf("--open opened %q, want %q", opened, pdf)
	}
	if !strings.Contains(out.String(), pdf) {
		t.Errorf("output does not name the PDF: %s", out.String())
	}
}

func TestRunDeckBuildNeedsOutput(t *testing.T) {
	spec := filepath.Join(t.TempDir(), "plan.json")
	writeFile(t, spec, tinySpec)
	var opened string
	err := runDeck([]string{"build", spec}, &bytes.Buffer{}, fakeDeckDeps(&opened))
	if !errors.Is(err, errNoOutput) {
		t.Fatalf("err = %v, want errNoOutput", err)
	}
	err = runDeck([]string{"build", spec, "-o", filepath.Join(t.TempDir(), "x.png")}, &bytes.Buffer{}, fakeDeckDeps(&opened))
	if !errors.Is(err, errNotPDF) {
		t.Fatalf("err = %v, want errNotPDF", err)
	}
}

func TestRunDeckCheck(t *testing.T) {
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "good.json"), filepath.Join(dir, "bad.json")
	writeFile(t, good, tinySpec)
	writeFile(t, bad, `{"title":"x","slides":[{"layout":"cards","title":"t"}]}`)
	var opened string
	if err := runDeck([]string{"check", good}, &bytes.Buffer{}, fakeDeckDeps(&opened)); err != nil {
		t.Fatalf("check good: %v", err)
	}
	var se *deck.SpecError
	if err := runDeck([]string{"check", bad}, &bytes.Buffer{}, fakeDeckDeps(&opened)); !errors.As(err, &se) {
		t.Fatalf("check bad: err = %v, want a *deck.SpecError", err)
	}
}

// The example is what agents copy: it must be valid and use every layout.
func TestRunDeckExampleIsValid(t *testing.T) {
	var out bytes.Buffer
	var opened string
	if err := runDeck([]string{"example"}, &out, fakeDeckDeps(&opened)); err != nil {
		t.Fatal(err)
	}
	d, err := deck.Parse(strings.NewReader(out.String()))
	if err != nil {
		t.Fatalf("the example does not validate: %v", err)
	}
	used := map[string]bool{}
	for _, s := range d.Slides {
		used[s.Layout] = true
	}
	for _, l := range deck.Layouts() {
		if !used[l] {
			t.Errorf("the example never uses layout %q", l)
		}
	}
}

func TestRunDeckUsage(t *testing.T) {
	var opened string
	for _, args := range [][]string{nil, {"nope"}, {"build"}, {"check"}} {
		if err := runDeck(args, &bytes.Buffer{}, fakeDeckDeps(&opened)); !isUsage(err) {
			t.Errorf("%v: want a usage error, got %v", args, err)
		}
	}
}

// --plan records the deck for the plan, which is what unlocks the plan gate.
func TestRunDeckBuildPlanUnlocksTheGate(t *testing.T) {
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	plan := filepath.Join(repo, "odd", "tasks", "f.md")
	writeFile(t, plan, "## T1\n- [ ] RED\n")
	spec := filepath.Join(repo, "odd", "f.json")
	writeFile(t, spec, tinySpec)
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)

	raw, _ := json.Marshal(map[string]any{"tool_name": "Edit", "cwd": repo, "tool_input": map[string]string{"file_path": filepath.Join(repo, "main.go")}})
	payload := string(raw) // marshalled: Windows paths carry backslashes
	gate := func() string {
		var out bytes.Buffer
		deck.Gate(strings.NewReader(payload), &out, deck.GateOptions{Cache: cache})
		return out.String()
	}
	if gate() == "" {
		t.Fatal("precondition: the gate must block before the deck")
	}
	var opened string
	if err := runDeck([]string{"build", spec, "-o", filepath.Join(t.TempDir(), "f.pdf"), "--plan", plan}, &bytes.Buffer{}, fakeDeckDeps(&opened)); err != nil {
		t.Fatal(err)
	}
	if g := gate(); g != "" {
		t.Errorf("after build --plan the gate must allow, got %s", g)
	}
}

func TestRunDeckCheckJSON(t *testing.T) {
	dir := t.TempDir()
	good, bad, broken := filepath.Join(dir, "good.json"), filepath.Join(dir, "bad.json"), filepath.Join(dir, "broken.json")
	writeFile(t, good, tinySpec)
	writeFile(t, bad, `{"title":"x","slides":[{"layout":"cover","title":"c"},{"layout":"cards","title":"t"}]}`)
	writeFile(t, broken, `{"title":`)
	var opened string
	var out bytes.Buffer
	if err := runDeck([]string{"check", good, "--json"}, &out, fakeDeckDeps(&opened)); err != nil || out.String() != "{\"problems\":[]}\n" {
		t.Fatalf("good = %q (%v), want {\"problems\":[]}", out.String(), err)
	}

	out.Reset()
	var code exitCode
	if err := runDeck([]string{"check", bad, "--json"}, &out, fakeDeckDeps(&opened)); !errors.As(err, &code) || code != 1 {
		t.Fatalf("bad: err = %v, want exit 1", err)
	}
	var got struct{ Problems []api.DeckProblem }
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || len(got.Problems) == 0 || got.Problems[0].Slide != 2 {
		t.Fatalf("bad = %s (%v), want a problem on slide 2", out.String(), err)
	}

	out.Reset()
	if err := runDeck([]string{"check", broken, "--json"}, &out, fakeDeckDeps(&opened)); !errors.As(err, &code) || code != 1 {
		t.Fatalf("broken: err = %v, want exit 1", err)
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || len(got.Problems) != 1 || got.Problems[0].Slide != 0 {
		t.Fatalf("broken = %s (%v), want one deck-wide problem", out.String(), err)
	}
}

func TestDeckCoreBuildTurnsSpecAndLayoutFailuresIntoProblems(t *testing.T) {
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "good.deck.json"), filepath.Join(dir, "bad.deck.json")
	writeFile(t, good, tinySpec)
	writeFile(t, bad, `{"title":"x","slides":[{"layout":"cover","title":"c"},{"layout":"cards","title":"t"}]}`)
	var opened string
	d := fakeDeckDeps(&opened)

	var steps []string
	pdf := filepath.Join(dir, "good.pdf")
	if p, err := d.coreBuild(good, pdf, func(s string) { steps = append(steps, s) }); err != nil || p != nil {
		t.Fatalf("good = %v (%v), want no problems", p, err)
	}
	if _, err := os.Stat(pdf); err != nil || len(steps) != 4 {
		t.Fatalf("good: pdf %v, steps %v; want the PDF and four steps", err, steps)
	}

	if p, err := d.coreBuild(bad, filepath.Join(dir, "bad.pdf"), func(string) {}); err != nil || len(p) == 0 || p[0].Slide != 2 {
		t.Fatalf("bad = %+v (%v), want a problem on slide 2", p, err)
	}

	run := d.run
	d.run = func(name string, args ...string) ([]byte, error) {
		if slices.Contains(args, "--dump-dom") {
			return []byte(`<html data-overflow="2">`), nil
		}
		return run(name, args...)
	}
	want := []api.DeckProblem{{Slide: 2, Text: "slide 2 overflows its margins: shorten the text or split the slide"}}
	if p, err := d.coreBuild(good, filepath.Join(dir, "o.pdf"), func(string) {}); err != nil || !reflect.DeepEqual(p, want) {
		t.Fatalf("overflow = %+v (%v), want %+v", p, err, want)
	}
}
