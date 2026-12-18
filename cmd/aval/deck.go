package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/deck"
)

const deckUsage = `usage:
  aval deck build <spec.json> -o <out.pdf> [--plan <odd/tasks/plan.md>] [--open]
  aval deck check <spec.json> [--json]  validate the spec (layouts, required fields, text limits);
                                        --json prints {"problems": [{"slide", "text"}]}, exit 1 on any
  aval deck example                     print a complete spec that uses every layout

layouts:
`

// deckDeps is what the command needs from the machine, injectable for tests.
type deckDeps struct {
	browser func() (string, error)
	run     deck.Runner
	open    func(path string) error
}

func realDeckDeps() deckDeps {
	return deckDeps{
		browser: func() (string, error) { return deck.FindBrowser(deck.OSEnv(runtime.GOOS)) },
		run:     deck.ExecRunner,
		open:    openFile,
	}
}

func usageErr() error { return newUsage(deckUsage + deck.Help()) }

func runDeck(args []string, out io.Writer, d deckDeps) error {
	if len(args) == 0 {
		return usageErr()
	}
	switch args[0] {
	case "example":
		fmt.Fprint(out, deck.Example())
		return nil
	case "check":
		if len(args) == 3 && args[2] == "--json" {
			return deckCheckJSON(args[1], out)
		}
		if len(args) != 2 {
			return usageErr()
		}
		if _, err := readSpec(args[1]); err != nil {
			return err
		}
		fmt.Fprintln(out, "deck: spec is valid")
		return nil
	case "build":
		return deckBuild(args[1:], out, d)
	}
	return usageErr()
}

// deckCheckJSON prints every problem of the spec at path as decks.check
// answers it, and exits 1 when there is one.
func deckCheckJSON(path string, out io.Writer) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	problems := append([]api.DeckProblem{}, deckProblems(f)...)
	if err := json.NewEncoder(out).Encode(api.DeckCheck{Problems: problems}); err != nil {
		return err
	}
	if len(problems) > 0 {
		return exitCode(1)
	}
	return nil
}

// deckProblems reads and validates a spec as `aval deck check` does: a spec
// that does not parse is one problem of the whole deck (slide 0).
func deckProblems(r io.Reader) []api.DeckProblem {
	_, err := deck.Parse(r)
	return specProblems(err)
}

// specProblems turns a failed Parse or Build into the spec's problems, nil
// when err is not the spec's fault.
func specProblems(err error) []api.DeckProblem {
	var se *deck.SpecError
	var oe *deck.OverflowError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &oe):
		problems := make([]api.DeckProblem, len(oe.Slides))
		for i, n := range oe.Slides {
			slide, _ := strconv.Atoi(n)
			problems[i] = api.DeckProblem{Slide: slide, Text: fmt.Sprintf("slide %s overflows its margins: shorten the text or split the slide", n)}
		}
		return problems
	case !errors.As(err, &se) || len(se.Problems) == 0: // an empty SpecError still fails the spec
		return []api.DeckProblem{{Text: err.Error()}}
	}
	problems := make([]api.DeckProblem, len(se.Problems))
	for i, p := range se.Problems {
		problems[i] = api.DeckProblem{Slide: p.Slide, Text: p.Text}
	}
	return problems
}

// coreBuild is decks.build's DeckBuild: a spec that fails validation or the
// layout check gives its problems, any other failure an error.
func (d deckDeps) coreBuild(spec, pdf string, step func(string)) ([]api.DeckProblem, error) {
	f, err := os.Open(spec)
	if err != nil {
		return nil, err
	}
	dk, err := deck.Parse(f)
	f.Close()
	if err != nil {
		step("validate")
		return specProblems(err), nil
	}
	browser, err := d.browser()
	if err != nil {
		return nil, err
	}
	err = deck.Build(dk, pdf, deck.BuildOptions{Browser: browser, Run: d.run, Step: step})
	var se *deck.SpecError
	var oe *deck.OverflowError
	if errors.As(err, &se) || errors.As(err, &oe) {
		return specProblems(err), nil
	}
	return nil, err
}

func readSpec(path string) (deck.Deck, error) {
	f, err := os.Open(path)
	if err != nil {
		return deck.Deck{}, err
	}
	defer f.Close()
	return deck.Parse(f)
}

func deckBuild(args []string, out io.Writer, d deckDeps) error {
	var spec, pdf, plan string
	open := false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-o" || a == "--out":
			if i+1 >= len(args) {
				return usageErr()
			}
			i++
			pdf = args[i]
		case a == "--plan":
			if i+1 >= len(args) {
				return usageErr()
			}
			i++
			plan = args[i]
		case a == "--open":
			open = true
		case strings.HasPrefix(a, "-"):
			return newUsage(fmt.Sprintf("unknown flag %s\n%s", a, deckUsage))
		case spec == "":
			spec = a
		default:
			return usageErr()
		}
	}
	if spec == "" {
		return usageErr()
	}
	if pdf == "" {
		return errNoOutput
	}
	if !strings.EqualFold(filepath.Ext(pdf), ".pdf") {
		return fmt.Errorf("%w, got %s", errNotPDF, pdf)
	}
	pdf, err := filepath.Abs(pdf)
	if err != nil {
		return err
	}

	dk, err := readSpec(spec)
	if err != nil {
		return err
	}
	browser, err := d.browser()
	if err != nil {
		return err
	}
	if err := deck.Build(dk, pdf, deck.BuildOptions{Browser: browser, Run: d.run}); err != nil {
		return err
	}

	// Keep the spec beside the PDF: it is the editable source of the deck.
	keep := strings.TrimSuffix(pdf, filepath.Ext(pdf)) + ".deck.json"
	if src, _ := filepath.Abs(spec); src != keep {
		b, err := os.ReadFile(spec)
		if err != nil {
			return err
		}
		if err := os.WriteFile(keep, b, 0o644); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "deck: %d slides → %s\n      source: %s\n", len(dk.Slides), pdf, keep)

	// --plan records the deck for the plan: the plan gate lets the work start.
	if plan != "" {
		cache, err := deck.PlanCacheDir()
		if err != nil {
			return err
		}
		if err := deck.AckPlan(cache, plan, time.Now()); err != nil {
			return fmt.Errorf("the PDF is built but the plan could not be recorded: %w", err)
		}
		fmt.Fprintf(out, "      plan: %s recorded, execution unlocked\n", plan)
	}

	if open {
		if err := d.open(pdf); err != nil {
			fmt.Fprintf(out, "deck: could not open the PDF: %v\n", err)
		}
	}
	return nil
}

// openFile shows a file with the system's default application.
func openFile(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", path).Start()
	case "windows":
		return exec.Command("cmd", "/c", "start", "", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}

// errNoOutput is deck build without -o; errNotPDF an -o that is not a .pdf.
var (
	errNoOutput = errors.New("aval deck build needs -o <out.pdf>: where the deck is saved")
	errNotPDF   = errors.New("the output must be a .pdf file")
)
