package tests

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// AC-6: every release carries install.ps1 and lists it in SHA256SUMS.
func TestGoReleaserShipsInstallPs1(t *testing.T) {
	cfg := read(t, ".goreleaser.yaml")
	for _, section := range []string{"checksum", "release"} {
		m := regexp.MustCompile(`(?ms)^` + section + `:\n(.*?)(?:^\S|\z)`).FindStringSubmatch(cfg)
		if m == nil {
			t.Fatalf(".goreleaser.yaml has no %s section", section)
		}
		if !regexp.MustCompile(`extra_files:[^\n]*\n\s*- glob: install\.ps1`).MatchString(m[1]) {
			t.Errorf(".goreleaser.yaml %s must list `extra_files: - glob: install.ps1`", section)
		}
	}
}

// The release workflow downloads install.ps1 with the archives, checks it
// against SHA256SUMS and attests it; the npm job, which downloads only the
// archives, must not fail on the extra line.
func TestReleaseWorkflowVerifiesInstallPs1(t *testing.T) {
	wf := workflows(t)["release.yml"]
	if !strings.Contains(wf, "--pattern install.ps1") {
		t.Error("release.yml verify must download install.ps1")
	}
	if !regexp.MustCompile(`(?m)^\s+install\.ps1\s*$`).MatchString(wf) {
		t.Error("release.yml must attest install.ps1 (attest-build-provenance subject-path)")
	}
	if !strings.Contains(wf, `grep -qF " install.ps1" SHA256SUMS`) {
		t.Error("release.yml verify must check that SHA256SUMS lists install.ps1")
	}
	if !strings.Contains(wf, "sha256sum -c --ignore-missing SHA256SUMS") {
		t.Error("the npm job downloads archives only, so it must check with --ignore-missing")
	}
}

// AC-7: the docs recommend download, read, run; never `irm | iex`. A line may
// name iex only to say it is never used.
func TestDocsNeverRecommendIex(t *testing.T) {
	files, _ := filepath.Glob(p("docs", "*.md"))
	files = append(files, p("README.md"))
	iex := regexp.MustCompile(`(?i)\biex\b|invoke-expression`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, l := range strings.Split(string(b), "\n") {
			if iex.MatchString(l) && !regexp.MustCompile(`(?i)\b(never|not|no)\b`).MatchString(l) {
				t.Errorf("%s:%d names iex without saying it is never used: %s", filepath.Base(f), i+1, l)
			}
		}
	}
}

func TestDocsShowDownloadReadRunInstallPs1(t *testing.T) {
	for _, f := range []string{"docs/guide.md", "docs/releasing.md"} {
		doc := read(t, f)
		for _, want := range []string{"install.ps1", "-Version", "gh attestation verify install.ps1"} {
			if !strings.Contains(doc, want) {
				t.Errorf("%s must show %q", f, want)
			}
		}
	}
	if !strings.Contains(read(t, "docs/guide.md"), "read it") {
		t.Error("docs/guide.md must say to read the script before running it")
	}
}
