//go:build unix

package main

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/deck"
)

func TestCoreDeckDirsAreTheRepoAndTheProjectFolderUnderDocuments(t *testing.T) {
	got := coreDeckDirs("/home/me")("/work/aval")
	want := []string{"/work/aval/docs/decks", filepath.Join("/home/me", "Documents", "aval", "decks", "aval")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("coreDeckDirs = %v, want %v", got, want)
	}
}

func TestCoreDeckSpecValidatesLikeAvalDeckAndDropsNotes(t *testing.T) {
	ok := `{"title": "T", "slides": [{"layout": "cover", "title": "C", "note": "say"}]}`
	got, err := coreDeckSpec(strings.NewReader(ok))
	if want := []api.DeckSlide{{Layout: "cover", Title: "C"}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("coreDeckSpec = %+v (%v), want %+v", got, err, want)
	}
	var spec *deck.SpecError
	if _, err := coreDeckSpec(strings.NewReader(`{"title": "T", "slides": [{"layout": "cards", "title": "C"}]}`)); !errors.As(err, &spec) {
		t.Errorf("a spec without a cover = %v, want a *deck.SpecError", err)
	}
}
