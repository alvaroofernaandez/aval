//go:build unix || windows

package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/memory"
	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/deck"
)

// coreDeckDirs are the two places skills/aval-plan-deck names for a repo's
// decks: <root>/docs/decks and ~/Documents/aval/decks/<project>. Without a
// home only the first.
func coreDeckDirs(home string) func(root string) []string {
	return func(root string) []string {
		dirs := []string{filepath.Join(root, "docs", "decks")}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, "Documents", "aval", "decks", filepath.Base(root)))
		}
		return dirs
	}
}

// coreMemory is memory.search: the search `aval memory search` runs, on the
// store it opens by default, one open per call. A blank query is the caller's
// error and still matches memory.ErrEmpty.
// coreMemoryOption is the core's memory source and its store name, for a
// store openMemory can open; another AVAL_MEMORY_STORE wires none, so
// memory.status says so instead of every search failing.
func coreMemoryOption(c cmdIO) (func(context.Context, api.MemorySearchParams) ([]api.MemoryHit, error), string) {
	store := cmp.Or(c.env("AVAL_MEMORY_STORE"), "sqlite")
	if store != "sqlite" && store != "engram" {
		return nil, ""
	}
	return coreMemory(c), store
}

func coreMemory(c cmdIO) func(context.Context, api.MemorySearchParams) ([]api.MemoryHit, error) {
	return func(ctx context.Context, p api.MemorySearchParams) ([]api.MemoryHit, error) {
		store, closeStore, err := openMemory(c, "")
		if err != nil {
			return nil, err
		}
		defer closeStore()
		found, err := store.Search(ctx, memory.Query{Text: p.Query, Project: p.Project, Type: p.Type, Limit: p.Limit})
		if errors.Is(err, memory.ErrEmpty) {
			return nil, fmt.Errorf("%w: %w", api.ErrBadRequest, err)
		}
		if err != nil {
			return nil, err
		}
		hits := make([]api.MemoryHit, 0, len(found))
		for _, o := range found {
			h := api.MemoryHit{ID: o.ID, Project: o.Project, Type: o.Type, Scope: o.Scope, Title: o.Title, Content: o.Content, TopicKey: o.TopicKey}
			if !o.CreatedAt.IsZero() {
				h.CreatedAt = o.CreatedAt.UTC().Format(time.RFC3339)
			}
			hits = append(hits, h)
		}
		return hits, nil
	}
}

// coreDeckSpec is decks.get's parser: the spec read and validated as `aval
// deck build` reads it, without the speaker notes, tables or chips.
func coreDeckSpec(r io.Reader) ([]api.DeckSlide, error) {
	d, err := deck.Parse(r)
	if err != nil {
		return nil, err
	}
	slides := make([]api.DeckSlide, 0, len(d.Slides))
	for _, s := range d.Slides {
		out := api.DeckSlide{Layout: s.Layout, Eyebrow: s.Eyebrow, Title: s.Title, Lede: s.Lede}
		for _, it := range s.Items {
			out.Items = append(out.Items, api.DeckItem{Title: it.Title, Text: it.Text, Tag: it.Tag, Tone: it.Tone})
		}
		slides = append(slides, out)
	}
	return slides, nil
}
