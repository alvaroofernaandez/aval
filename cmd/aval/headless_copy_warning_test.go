package main

import (
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/plan"
	"github.com/alvaroofernaandez/aval/internal/core/platform"
	"github.com/alvaroofernaandez/aval/internal/i18n"
	"github.com/alvaroofernaandez/aval/internal/ui/cli"
)

// Without symlink privilege Windows installs managed copies, and the report
// says why and how to get links. Elsewhere, and with links, it stays silent.
func TestHeadlessWarnsWhenWindowsFallsBackToCopies(t *testing.T) {
	cases := []struct {
		name     string
		lang     i18n.Lang
		goos     string
		symlinks bool
		warns    bool
	}{
		{"windows without symlinks", i18n.English, "windows", false, true},
		{"windows without symlinks, es", i18n.Spanish, "windows", false, true},
		{"windows with symlinks", i18n.English, "windows", true, false},
		{"macos forced copy", i18n.English, "darwin", false, false},
		{"linux with symlinks", i18n.English, "linux", true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, r, _ := headlessFixture(t, true)
			var b strings.Builder
			pf := platform.Platform{OS: c.goos, Arch: "amd64"}
			if err := runHeadlessTo(&b, cli.Plain().WithLang(c.lang), &plan.Plan{}, pf, r, c.symlinks, true); err != nil {
				t.Fatal(err)
			}
			warning := i18n.New(c.lang).T("cli.install.warn.copies", nil)
			if warning == "cli.install.warn.copies" || warning == "" {
				t.Fatalf("the catalog has no cli.install.warn.copies text in %v", c.lang)
			}
			if got := strings.Contains(b.String(), warning); got != c.warns {
				t.Errorf("warning present = %v, want %v in:\n%s", got, c.warns, b.String())
			}
		})
	}
}
