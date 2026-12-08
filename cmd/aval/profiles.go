package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// runProfiles is `aval profiles`: one line per install.manifest profile with
// its detail and how many entries it installs on this machine. It reads the
// manifest and the repo's fan-out directory and writes nothing.
func runProfiles(repo, home string, args []string, out io.Writer, tr i18n.Translator) error {
	if len(args) > 0 {
		return newUsage("usage: aval profiles")
	}
	m, p, _, err := buildPlan(repo, home)
	if err != nil {
		return err
	}
	if len(m.Profiles) == 0 {
		fmt.Fprintln(out, tr.T("cli.profiles.none", nil))
		return nil
	}

	entries := make([]int, len(m.Profiles))
	idW, detailW := 0, 0
	for i, prof := range m.Profiles {
		for _, g := range p.Groups {
			if slices.Contains(prof.Groups, g.ID) {
				entries[i] += len(g.Actions)
			}
		}
		idW = max(idW, len(prof.ID))
		detailW = max(detailW, utf8.RuneCountInString(prof.Detail))
	}
	for i, prof := range m.Profiles {
		pad := strings.Repeat(" ", detailW-utf8.RuneCountInString(prof.Detail))
		fmt.Fprintf(out, "%-*s  %s%s  (%s)\n", idW, prof.ID, prof.Detail, pad,
			tr.N("cli.profiles.entries", entries[i], nil))
	}
	return nil
}
