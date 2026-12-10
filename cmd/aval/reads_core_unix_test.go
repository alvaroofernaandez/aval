//go:build unix

package main

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestCoreDeckDirsAreTheRepoAndTheProjectFolderUnderDocuments(t *testing.T) {
	got := coreDeckDirs("/home/me")("/work/aval")
	want := []string{"/work/aval/docs/decks", filepath.Join("/home/me", "Documents", "aval", "decks", "aval")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("coreDeckDirs = %v, want %v", got, want)
	}
}
