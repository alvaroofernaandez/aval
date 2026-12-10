//go:build unix

package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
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
	dirs := []string{filepath.Join(root, "docs", "decks")}
	if s.o.DeckDirs != nil {
		dirs = s.o.DeckDirs(root)
	}
	out := []DeckInfo{}
	for _, dir := range dirs {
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
		info := PlanInfo{File: filepath.ToSlash(rel), Items: []PlanItem{}}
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
