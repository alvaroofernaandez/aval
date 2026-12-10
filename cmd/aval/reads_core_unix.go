//go:build unix

package main

import "path/filepath"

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
