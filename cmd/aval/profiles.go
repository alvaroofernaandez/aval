package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/alvaroofernaandez/aval/internal/core/manifest"
	"github.com/alvaroofernaandez/aval/internal/core/plan"
	"github.com/alvaroofernaandez/aval/internal/core/platform"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

// buildPlanFor is buildPlan narrowed to the named profile, if any. Both
// installers plan through it, so a profile means one thing in each.
func buildPlanFor(repo, home, profile string) (*manifest.Manifest, *plan.Plan, platform.Platform, error) {
	m, p, pf, err := buildPlan(repo, home)
	if err != nil || profile == "" {
		return m, p, pf, err
	}
	prof, err := m.Profile(profile)
	if err != nil {
		return nil, nil, pf, err
	}
	p.Preselect(prof.Groups)
	return m, p, pf, nil
}

// runInstallCmd runs `aval install` (or its legacy flags-only form): the
// installer resolves the repository itself, so with none found it opens the
// welcome screen instead of failing.
func runInstallCmd(c cmdIO, uiCfg uiSettings, repoFlag, home string, legacyInstall bool, opts installOpts) error {
	deps := realInstallDeps()
	deps.ui = uiCfg
	deps.out = c.stdout
	deps.profile = opts.profile
	deps.notify = func() {
		if legacyInstall {
			fmt.Fprintln(c.stderr, i18n.New(uiCfg.Lang).T("cli.install.deprecated", nil))
		}
		notifyIfOutdated(uiCfg, c.stderr)
	}
	return localizeErr(i18n.New(uiCfg.Lang), runInstallWith(func() (string, error) { return resolveRepoWith(repoFlag, c.env) },
		home, opts.dryRun, opts.yes, opts.copy, deps))
}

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
