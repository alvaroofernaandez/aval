package tests

import (
	"regexp"
	"strings"
	"testing"
)

// The Homebrew tap is a second repository the release writes to, so its token
// is the most dangerous secret in the pipeline. GoReleaser publishes a cask (the
// `brews` formula block is deprecated since v2.10) to alvaroofernaandez/homebrew-tap,
// never for a prerelease, with a token that only the publish job's GoReleaser
// step can read, from the environment preflight picks.
const tapTokenEnv = "HOMEBREW_TAP_TOKEN"

func TestGoReleaserPublishesTheTapCaskNotForPrereleases(t *testing.T) {
	cfg := read(t, ".goreleaser.yaml")
	if regexp.MustCompile(`(?m)^brews:`).MatchString(cfg) {
		t.Error(".goreleaser.yaml: `brews` is deprecated since GoReleaser v2.10; use `homebrew_casks`")
	}
	_, block, ok := strings.Cut(cfg, "\nhomebrew_casks:\n")
	if !ok {
		t.Fatal(".goreleaser.yaml: no homebrew_casks block")
	}
	for _, want := range []string{
		"skip_upload: auto", // -rc and -beta tags do not touch the tap
		"owner: alvaroofernaandez",
		"name: homebrew-tap",
		`token: "{{ .Env.` + tapTokenEnv + ` }}"`, // read from the environment, never written in the file
	} {
		if !strings.Contains(block, want) {
			t.Errorf(".goreleaser.yaml homebrew_casks: missing %q", want)
		}
	}
}

func TestTapTokenIsOnlyReadByTheGoReleaserPublishStep(t *testing.T) {
	for name, wf := range workflows(t) {
		n := strings.Count(wf, tapTokenEnv)
		if name != "release.yml" {
			if n != 0 {
				t.Errorf("%s: only release.yml may reference %s", name, tapTokenEnv)
			}
			continue
		}
		if n != 2 { // the env key and its secrets. reference, on one line
			t.Fatalf("release.yml: %s must appear only in the publish step env line, found %d", tapTokenEnv, n)
		}
		var holders []string
		for job, body := range jobs(wf) {
			if strings.Contains(body, tapTokenEnv) {
				holders = append(holders, job)
			}
		}
		if len(holders) != 1 || holders[0] != "publish" {
			t.Fatalf("release.yml: %s may only be read by the publish job, found in %v", tapTokenEnv, holders)
		}
		publish := jobs(wf)["publish"]
		if !strings.Contains(publish, chosenEnv) {
			t.Errorf("release.yml: the publish job must take its environment from preflight (%s)", chosenEnv)
		}
		var step string
		for _, s := range strings.Split(publish, "\n      - ") {
			if strings.Contains(s, tapTokenEnv) {
				step = s
			}
		}
		if !strings.Contains(step, "goreleaser release --clean") {
			t.Errorf("release.yml: %s must be passed only in the step that runs `goreleaser release --clean`", tapTokenEnv)
		}
		if !strings.Contains(step, tapTokenEnv+": ${{ secrets."+tapTokenEnv+" }}") {
			t.Errorf("release.yml: %s must come from `secrets.%s`", tapTokenEnv, tapTokenEnv)
		}
		if top, _, _ := strings.Cut(wf, "\njobs:\n"); strings.Contains(top, "secrets.") {
			t.Error("release.yml: no secret may be read at workflow level")
		}
	}
}

func TestVerifyChecksTheTapCask(t *testing.T) {
	verify := jobs(workflows(t)["release.yml"])["verify"]
	for _, want := range []string{
		"repos/alvaroofernaandez/homebrew-tap/contents/Casks/aval.rb", // the tap that must follow the release
		"Casks/aval.rb", // the file GoReleaser writes
		`"$TAG" != *-*`, // only a stable release touches the tap
		"darwin_amd64",  // every archive the cask lists
		"darwin_arm64",
		"linux_amd64",
		"linux_arm64",
		"SHA256SUMS", // the digests come from the verified release
	} {
		if !strings.Contains(verify, want) {
			t.Errorf("release.yml verify: the tap check is missing %q", want)
		}
	}
	if strings.Contains(verify, tapTokenEnv) {
		t.Errorf("release.yml verify: the tap is public and verify must not hold %s", tapTokenEnv)
	}
}
