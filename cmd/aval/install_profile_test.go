package main

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alvaroofernaandez/aval/internal/core/manifest"
	"github.com/alvaroofernaandez/aval/internal/core/plan"
	"github.com/alvaroofernaandez/aval/internal/i18n"
	"github.com/alvaroofernaandez/aval/internal/ui"
)

// realManifest loads the install.manifest this checkout ships.
func realManifest(t *testing.T) (repo string, m *manifest.Manifest) {
	t.Helper()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	m, err = manifest.Load(filepath.Join(repo, "install.manifest"))
	if err != nil {
		t.Fatal(err)
	}
	return repo, m
}

var labelRe = regexp.MustCompile(`~/\S+`)

// headlessLabels runs `install --yes --dry-run` in process and returns the
// sorted destinations it reports.
func headlessLabels(t *testing.T, repo, profile string) ([]string, error) {
	t.Helper()
	var out bytes.Buffer
	deps := installDeps{
		isTTY:   func(uintptr) bool { return false },
		out:     &out,
		profile: profile,
	}
	err := runInstallWith(func() (string, error) { return repo, nil }, t.TempDir(), true, true, false, deps)
	got := labelRe.FindAllString(out.String(), -1)
	slices.Sort(got)
	return got, err
}

// tuiLabels opens the select screen in process and returns the sorted
// destinations it has ticked before any key is pressed.
func tuiLabels(t *testing.T, repo, profile string, keys ...string) ([]string, error) {
	t.Helper()
	var got []string
	deps := installDeps{
		isTTY:   func(uintptr) bool { return true },
		profile: profile,
		run: func(tm tea.Model) (tea.Model, error) {
			m := tm.(ui.Model)
			for _, k := range keys {
				m, _ = step(m, keyMsg(k))
			}
			for _, a := range m.SelectedActions() {
				got = append(got, a.Label)
			}
			return m, nil
		},
		finish: func(string, string, bool) error { return nil },
	}
	err := runInstallWith(func() (string, error) { return repo, nil }, t.TempDir(), true, false, false, deps)
	slices.Sort(got)
	return got, err
}

// The profile's actions, straight from the manifest: what both installers
// have to agree on.
func profileLabels(t *testing.T, repo string, m *manifest.Manifest, ids []string) []string {
	t.Helper()
	p, err := plan.Build(m, plan.Options{Repo: repo, Home: "/h", GOOS: "linux"})
	if err != nil {
		t.Fatal(err)
	}
	p.Preselect(ids)
	var out []string
	for _, a := range p.SelectedActions() {
		out = append(out, a.Label)
	}
	slices.Sort(out)
	return out
}

func TestProfileTUIAndYesPlansAreIdentical(t *testing.T) {
	repo, m := realManifest(t)
	for _, prof := range m.Profiles {
		t.Run(prof.ID, func(t *testing.T) {
			want := profileLabels(t, repo, m, prof.Groups)
			yes, err := headlessLabels(t, repo, prof.ID)
			if err != nil {
				t.Fatal(err)
			}
			tui, err := tuiLabels(t, repo, prof.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(want) == 0 {
				t.Fatal("fixture: the profile has no actions")
			}
			if !slices.Equal(yes, want) {
				t.Errorf("--yes plan differs from the manifest\n got %v\nwant %v", yes, want)
			}
			if !slices.Equal(tui, yes) {
				t.Errorf("TUI plan differs from --yes\n tui %v\n yes %v", tui, yes)
			}
		})
	}
}

func TestProfilesNarrowTheInstall(t *testing.T) {
	repo, m := realManifest(t)
	all, err := headlessLabels(t, repo, "")
	if err != nil {
		t.Fatal(err)
	}
	minimal, err := headlessLabels(t, repo, "minimal")
	if err != nil {
		t.Fatal(err)
	}
	if len(minimal) == 0 || len(minimal) >= len(all) {
		t.Errorf("minimal installs %d of %d, want fewer than all and not none", len(minimal), len(all))
	}
	// Regression: no profile still means every group that applies.
	var ids []string
	for _, g := range m.Groups {
		ids = append(ids, g.ID)
	}
	if want := profileLabels(t, repo, m, ids); !slices.Equal(all, want) {
		t.Errorf("without --profile --yes changed\n got %v\nwant %v", all, want)
	}
}

func TestTUIProfileSelectionCanBeAdjusted(t *testing.T) {
	repo, _ := realManifest(t)
	base, err := tuiLabels(t, repo, "minimal")
	if err != nil {
		t.Fatal(err)
	}
	// Space ticks or unticks the group under the cursor (the first one).
	adjusted, err := tuiLabels(t, repo, "minimal", " ")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Equal(base, adjusted) {
		t.Errorf("toggling a group left the selection unchanged: %v", base)
	}
}

func TestUnknownProfileFailsBeforeAnythingRuns(t *testing.T) {
	repo, _ := realManifest(t)
	if _, err := headlessLabels(t, repo, "nope"); !errors.Is(err, manifest.ErrUnknownProfile) {
		t.Errorf("--yes: err = %v, want ErrUnknownProfile", err)
	}
	if _, err := tuiLabels(t, repo, "nope"); !errors.Is(err, manifest.ErrUnknownProfile) {
		t.Errorf("TUI: err = %v, want ErrUnknownProfile", err)
	}
}

// BenchmarkProfilePlan measures the profile budget (issue 51): a profile's
// plan under 50 ms and `aval profiles` under 100 ms, on the real manifest.
func BenchmarkProfilePlan(b *testing.B) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		m, p, _, err := buildPlan(repo, b.TempDir())
		if err != nil {
			b.Fatal(err)
		}
		if err := applyProfile(m, p, "go"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkProfilesCommand(b *testing.B) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if err := runProfiles(repo, b.TempDir(), nil, io.Discard, i18n.New(i18n.English)); err != nil {
			b.Fatal(err)
		}
	}
}
