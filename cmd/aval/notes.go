package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/notes"
	"github.com/alvaroofernaandez/aval/internal/relay"
)

const notesUsage = "usage: aval notes [add decision|gotcha|next TEXT [--evidence PATH]]"

var errNotesSecret = errors.New("notes: the text looks like a credential; nothing was written")

func notesFile(root string) string { return filepath.Join(root, ".aval", "notes.md") }

// readNotes returns the notes of root and a check that an evidence path,
// relative to root, still exists.
func readNotes(root string) ([]notes.Note, func(string) bool) {
	b, _ := os.ReadFile(notesFile(root))
	exists := func(p string) bool { _, err := os.Stat(filepath.Join(root, p)); return err == nil }
	return notes.Parse(b), exists
}

// runNotes runs `aval notes [add ...]` for the repository at root.
func runNotes(sub []string, root string, now time.Time, c cmdIO) error {
	if len(sub) == 0 {
		ns, _ := readNotes(root)
		_, err := c.stdout.Write(notes.Format(ns))
		return err
	}
	if sub[0] != "add" || len(sub) < 3 {
		return newUsage(notesUsage)
	}
	args, evidence := sub[2:], ""
	if i := slices.Index(args, "--evidence"); i >= 0 {
		if i+1 >= len(args) {
			return newUsage(notesUsage)
		}
		evidence, args = args[i+1], append(slices.Clone(args[:i]), args[i+2:]...)
	}
	n, err := notes.New(now, sub[1], strings.Join(args, " "), evidence)
	if err != nil {
		return err
	}
	if relay.Redact(n.Text+" "+n.Evidence) != n.Text+" "+n.Evidence {
		return errNotesSecret
	}
	ns, exists := readNotes(root)
	ns = notes.Prune(append(ns, n), now, exists)
	dir := filepath.Dir(notesFile(root))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// The folder ignores itself: no edit to .gitignore, and it works in worktrees.
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("*\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(notesFile(root), notes.Format(ns), 0o644)
}
