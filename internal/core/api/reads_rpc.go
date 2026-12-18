package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/run"
	"github.com/alvaroofernaandez/aval/internal/diffreview"
)

// readRoot is the root of the repository holding cwd; an empty cwd is a bad
// request, never the core's own directory.
func readRoot(cwd string) (string, *Error) {
	if cwd == "" {
		return "", errorf(ErrBadRequest, "cwd is required")
	}
	root, _, err := diffreview.Locate(cwd)
	if err != nil {
		return "", reviewError(err)
	}
	return root, nil
}

// deckSuffix ends the name of a deck spec.
const deckSuffix = ".deck.json"

// decksLs lists the decks of the repository holding cwd, sorted by name. The
// source dirs are Options.DeckDirs, <root>/docs/decks when nil.
func (s *Server) decksLs(_ *conn, params json.RawMessage) (any, *Error) {
	var p DecksLsParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	root, e := readRoot(p.Cwd)
	if e != nil {
		return nil, e
	}
	out := []DeckInfo{}
	for _, dir := range s.deckDirs(root) {
		ents, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, errorf(ErrInternal, "%v", err)
		}
		for _, ent := range ents {
			if name, ok := strings.CutSuffix(ent.Name(), deckSuffix); ok && !ent.IsDir() {
				out = append(out, deckInfo(dir, name))
			}
		}
	}
	slices.SortFunc(out, func(a, b DeckInfo) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Spec, b.Spec)) })
	return out, nil
}

// deckDirs are the dirs that may hold the decks of root: Options.DeckDirs,
// <root>/docs/decks when nil.
func (s *Server) deckDirs(root string) []string {
	if s.o.DeckDirs != nil {
		return s.o.DeckDirs(root)
	}
	return []string{filepath.Join(root, "docs", "decks")}
}

// findSpec is the dir of the first deck dir of root holding <name>.deck.json;
// false when none does.
func (s *Server) findSpec(root, name string) (string, bool) {
	for _, dir := range s.deckDirs(root) {
		if fi, err := os.Stat(filepath.Join(dir, name+deckSuffix)); err == nil && !fi.IsDir() {
			return dir, true
		}
	}
	return "", false
}

// decksGet is one deck with its slides. The name is a bare deck name, never a
// path, so a client cannot read a file outside the deck dirs.
func (s *Server) decksGet(_ *conn, params json.RawMessage) (any, *Error) {
	d, f, e := s.openDeck("decks.get", params)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	parse := s.o.DeckSpec
	if parse == nil {
		parse = decodeSlides
	}
	var err error
	if d.Slides, err = parse(f); err != nil {
		return nil, errorf(ErrBadRequest, "%v", err)
	}
	return d, nil
}

func (s *Server) decksCheck(_ *conn, params json.RawMessage) (any, *Error) {
	if s.o.DeckCheck == nil {
		return nil, errorf(ErrInternal, "this core cannot check decks")
	}
	_, f, e := s.openDeck("decks.check", params)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	return DeckCheck{Problems: append([]DeckProblem{}, s.o.DeckCheck(f)...)}, nil
}

func (s *Server) decksBuild(_ *conn, params json.RawMessage) (any, *Error) {
	if s.o.DeckBuild == nil {
		return nil, errorf(ErrInternal, "this core cannot build decks")
	}
	d, f, e := s.openDeck("decks.build", params)
	if e != nil {
		return nil, e
	}
	f.Close()
	s.mu.Lock()
	if s.building[d.Spec] {
		s.mu.Unlock()
		return nil, errorf(ErrBadRequest, "the deck %q is already building", d.Name)
	}
	if s.building == nil {
		s.building = map[string]bool{}
	}
	s.building[d.Spec] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.building, d.Spec)
		s.mu.Unlock()
	}()
	progress := func(step, pdf string) {
		s.mu.Lock()
		s.publish(Event{Event: EvDeck, Name: d.Name, Step: step, PDF: pdf})
		s.mu.Unlock()
	}
	pdf := strings.TrimSuffix(d.Spec, deckSuffix) + ".pdf"
	problems, err := s.o.DeckBuild(d.Spec, pdf, func(step string) { progress(step, "") })
	if len(problems) > 0 {
		data, _ := json.Marshal(DeckCheck{Problems: problems})
		return nil, &Error{Code: ErrBadRequest.Code, Message: fmt.Sprintf("the deck %q fails its checks: %s", d.Name, problems[0].Text), Data: data}
	}
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	progress("done", pdf)
	return DeckBuilt{PDF: pdf}, nil
}

// openDeck finds and opens the spec a DecksGetParams names, for method.
func (s *Server) openDeck(method string, params json.RawMessage) (DeckDetail, *os.File, *Error) {
	var p DecksGetParams
	if e := decode(params, &p); e != nil {
		return DeckDetail{}, nil, e
	}
	if p.Name == "" || p.Name == "." || p.Name == ".." || strings.ContainsAny(p.Name, `/\`) {
		return DeckDetail{}, nil, errorf(ErrBadRequest, "%s needs a deck name, not a path: %q", method, p.Name)
	}
	root, e := readRoot(p.Cwd)
	if e != nil {
		return DeckDetail{}, nil, e
	}
	dir, ok := s.findSpec(root, p.Name)
	if !ok {
		return DeckDetail{}, nil, errorf(ErrNotFound, "no deck %q", p.Name)
	}
	d := DeckDetail{DeckInfo: deckInfo(dir, p.Name)}
	f, err := os.Open(d.Spec)
	if err != nil {
		return DeckDetail{}, nil, errorf(ErrInternal, "%v", err)
	}
	return d, f, nil
}

// decodeSlides reads the slides of a spec without validating it.
func decodeSlides(r io.Reader) ([]DeckSlide, error) {
	var spec struct {
		Slides []DeckSlide `json:"slides"`
	}
	if err := json.NewDecoder(r).Decode(&spec); err != nil {
		return nil, err
	}
	return spec.Slides, nil
}

// planDeck is the deck of the plan file plan: none without a spec named after
// it, stale when the plan is newer than the spec. Slides is left out when the
// spec does not decode.
func (s *Server) planDeck(root, plan string, planMod time.Time) PlanDeck {
	name := strings.TrimSuffix(filepath.Base(plan), ".md")
	dir, ok := s.findSpec(root, name)
	if !ok {
		return PlanDeck{State: "none"}
	}
	spec := filepath.Join(dir, name+deckSuffix)
	d := PlanDeck{State: "ok"}
	if si, err := os.Stat(spec); err == nil && planMod.After(si.ModTime()) {
		d.State = "stale"
	}
	if f, err := os.Open(spec); err == nil {
		if slides, err := decodeSlides(f); err == nil {
			d.Slides = len(slides)
		}
		f.Close()
	}
	return d
}

// deckInfo is the deck name in dir. A spec without a PDF is not stale: there
// is nothing built to be out of date.
func deckInfo(dir, name string) DeckInfo {
	d := DeckInfo{Name: name, Spec: filepath.Join(dir, name+deckSuffix)}
	pdf := filepath.Join(dir, name+".pdf")
	pi, err := os.Stat(pdf)
	if err != nil {
		return d
	}
	d.PDF = &pdf
	d.Built = pi.ModTime().UTC().Format(time.RFC3339)
	if si, err := os.Stat(d.Spec); err == nil {
		d.Stale = si.ModTime().After(pi.ModTime())
	}
	return d
}

// planLs lists the odd/tasks/*.md files of the repository holding cwd with
// their task items, read as `aval run --task` reads them.
func (s *Server) planLs(_ *conn, params json.RawMessage) (any, *Error) {
	var p PlanLsParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	root, e := readRoot(p.Cwd)
	if e != nil {
		return nil, e
	}
	files, err := filepath.Glob(filepath.Join(root, "odd", "tasks", "*.md"))
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	out := []PlanInfo{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, errorf(ErrInternal, "%v", err)
		}
		rel, _ := filepath.Rel(root, f)
		var mod time.Time
		if fi, err := os.Stat(f); err == nil {
			mod = fi.ModTime()
		}
		info := PlanInfo{File: filepath.ToSlash(rel), Items: []PlanItem{}, Deck: s.planDeck(root, f, mod)}
		for _, it := range run.Items(string(b)) {
			info.Items = append(info.Items, PlanItem{ID: it.ID, Done: it.Done, Text: it.Text})
		}
		out = append(out, info)
	}
	return out, nil
}

// memoryTimeout bounds one search of the memory store.
const memoryTimeout = 10 * time.Second

// memoryBudget is how many bytes of hits a response may carry: MaxLine less
// room for the response envelope.
const memoryBudget = MaxLine - 4<<10

// memoryStatus tells "no store" from "no hits", which memory.search cannot.
func (s *Server) memoryStatus(_ *conn, _ json.RawMessage) (any, *Error) {
	if s.o.Memory == nil {
		return MemoryStatus{}, nil
	}
	return MemoryStatus{Backend: true, Store: s.o.MemoryStore}, nil
}

// memorySearch is the default memory store's search. Hits that would take the
// response past MaxLine are left out, the oldest first. It reads the store: it
// never holds s.mu.
func (s *Server) memorySearch(_ *conn, params json.RawMessage) (any, *Error) {
	var p MemorySearchParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	if strings.TrimSpace(p.Query) == "" || p.Limit < 0 {
		return nil, errorf(ErrBadRequest, "memory.search needs a query and a limit of 1 to %d", MemoryLimitMax)
	}
	out := []MemoryHit{}
	if s.o.Memory == nil {
		return out, nil
	}
	p.Limit = min(cmp.Or(p.Limit, MemoryLimitDefault), MemoryLimitMax)
	ctx, cancel := context.WithTimeout(context.Background(), memoryTimeout)
	defer cancel()
	hits, err := s.o.Memory(ctx, p)
	if errors.Is(err, ErrBadRequest) {
		return nil, errorf(ErrBadRequest, "%v", err)
	}
	if err != nil {
		return nil, errorf(ErrInternal, "%v", err)
	}
	size := 0
	for _, h := range hits {
		b, err := json.Marshal(h)
		if err != nil {
			return nil, errorf(ErrInternal, "%v", err)
		}
		if size += len(b) + 1; size > memoryBudget {
			break
		}
		out = append(out, h)
	}
	return out, nil
}
