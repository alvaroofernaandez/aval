package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/release"
)

// releaseRepoSlug is where the release bodies point their links and images.
const releaseRepoSlug = "alvaroofernaandez/aval"

const releaseUsage = `usage: aval release <command>

  status                 latest tags, unreleased commits, next suggested version
  patch | minor | major  cut a stable release
  rc | beta              cut the next prerelease of the upcoming version
  promote                turn the latest rc into the stable release (same commit)
  environment <tag>      the GitHub environment the tag publishes from (used by CI)
  npm-tag <tag>          the npm dist-tag the tag publishes under (used by CI)
  notes <tag>            the full release body: both notes, links pinned to the tag, the
                         commit list from --commits <file> folded in (used by CI)

  cut commands take --yes (skip the prompt) and --dry-run (show only)`

// newReleaseGate builds the checks a release must pass. A variable so tests
// can run without invoking the real test suite or gh.
var newReleaseGate = func(g release.Git, wd string) release.Gate {
	gate := release.Gate{Git: g, Remote: "origin", Branch: "main"}
	gate.RunTests = func() error {
		cmd := exec.Command("go", "test", "./...")
		cmd.Dir = wd
		if out, err := cmd.CombinedOutput(); err != nil {
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if len(lines) > 15 {
				lines = lines[len(lines)-15:]
			}
			return fmt.Errorf("%w\n%s", err, strings.Join(lines, "\n"))
		}
		return nil
	}
	gate.CI = func(sha string) (string, error) {
		if _, err := exec.LookPath("gh"); err != nil {
			return "", fmt.Errorf("%w: gh not installed", release.ErrNoCI)
		}
		cmd := exec.Command("gh", "run", "list", "--commit", sha, "--workflow", "ci.yml",
			"--json", "status,conclusion", "--limit", "5")
		cmd.Dir = wd
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("%w: gh could not list runs", release.ErrNoCI)
		}
		return ciVerdict(sha, out)
	}
	return gate
}

// ciVerdict reads `gh run list --json status,conclusion` output, newest run
// first. It returns "" when CI is green, otherwise why it is not.
func ciVerdict(sha string, raw []byte) (string, error) {
	var runs []struct {
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
	}
	if err := json.Unmarshal(raw, &runs); err != nil {
		return "", fmt.Errorf("unreadable gh output: %w", err)
	}
	if len(runs) == 0 {
		return fmt.Sprintf("no CI run found for %.7s", sha), nil
	}
	r := runs[0]
	switch {
	case r.Status != "completed":
		return "CI is still running", nil
	case r.Conclusion != "success":
		return "CI concluded " + r.Conclusion, nil
	}
	return "", nil
}

func runRelease(wd string, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return newUsage(releaseUsage)
	}
	g := release.NewGit(wd)
	switch kind := args[0]; kind {
	case "status":
		return releaseStatus(g, out)
	case "environment":
		return releaseRule(g, args[1:], out, release.Environment)
	case "npm-tag":
		return releaseRule(g, args[1:], out, release.NpmTag)
	case "notes":
		return releaseNotes(wd, args[1:], out)
	case "patch", "minor", "major", "rc", "beta", "promote":
		fs := flag.NewFlagSet("release "+kind, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		yes := fs.Bool("yes", false, "")
		dry := fs.Bool("dry-run", false, "")
		if err := fs.Parse(args[1:]); err != nil {
			return &usageError{msg: err.Error() + "\n" + releaseUsage, err: err}
		}
		gate := newReleaseGate(g, wd)
		gate.SkipTests = *dry
		return release.Cut(g, release.CutOptions{
			Kind: kind, Yes: *yes, DryRun: *dry, In: in, Out: out, Gate: gate,
		})
	}
	return newUsage(releaseUsage)
}

// releaseRule prints what a release rule answers for one tag, given every tag
// in the repository: the environment it publishes from, or its npm dist-tag.
// release.yml runs them so the rules live in Go, next to their tests.
func releaseRule(g release.Git, args []string, out io.Writer, rule func(release.Version, []release.Version) string) error {
	if len(args) != 1 {
		return newUsage(releaseUsage)
	}
	v, err := release.Parse(args[0])
	if err != nil || v.Tag() != args[0] {
		return newUsage(releaseUsage)
	}
	st, err := release.Inspect(g)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, rule(v, st.Tags))
	return err
}

// releaseNotes prints the body of a release from the notes files of the
// repository in wd. release.yml runs it before publishing, so a tag without
// notes fails there, and again after GoReleaser with its commit list.
func releaseNotes(wd string, args []string, out io.Writer) error {
	if len(args) == 0 {
		return newUsage(releaseUsage)
	}
	tag := args[0]
	fs := flag.NewFlagSet("release notes", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	commits := fs.String("commits", "", "")
	if err := fs.Parse(args[1:]); err != nil {
		return &usageError{msg: err.Error() + "\n" + releaseUsage, err: err}
	}
	enPath, esPath, err := release.NotesFiles(tag)
	if err != nil || fs.NArg() != 0 {
		return newUsage(releaseUsage)
	}
	in := release.BodyInput{Tag: tag, Repo: releaseRepoSlug}
	for _, f := range []struct {
		rel  string
		into *string
	}{{enPath, &in.EN}, {esPath, &in.ES}} {
		b, err := os.ReadFile(filepath.Join(wd, f.rel))
		if err != nil {
			return fmt.Errorf("%w: %s: %w", release.ErrNoNotes, f.rel, err)
		}
		*f.into = string(b)
	}
	if *commits != "" {
		file := *commits
		if !filepath.IsAbs(file) {
			file = filepath.Join(wd, file)
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		in.Commits = string(b)
	}
	body, err := release.Body(in)
	if err != nil {
		return err
	}
	_, err = io.WriteString(out, body)
	return err
}

func releaseStatus(g release.Git, out io.Writer) error {
	st, err := release.Inspect(g)
	if err != nil {
		return err
	}
	stable := release.LastStable(st.Tags)
	stableName := "none yet"
	if stable != (release.Version{}) {
		stableName = stable.Tag()
	}
	fmt.Fprintf(out, "Latest stable:      %s\n", stableName)

	var pre release.Version
	hasPre := false
	for _, t := range st.Tags {
		if t.IsPre() && t.Compare(stable) > 0 && (!hasPre || t.Compare(pre) > 0) {
			pre, hasPre = t, true
		}
	}
	if hasPre {
		fmt.Fprintf(out, "Latest prerelease:  %s (not promoted)\n", pre.Tag())
	}

	since := "the start"
	if st.HasLastTag {
		since = st.LastTag.Tag()
	}
	fmt.Fprintf(out, "Unreleased:         %d commit(s) since %s\n", len(st.SinceTag), since)

	if next, err := release.Next(st.Tags, st.Unreleased, ""); err == nil {
		fmt.Fprintf(out, "Next suggested:     %s  (aval release %s | rc)\n", next.Tag(), suggestedLevel(stable, next))
	} else if errors.Is(err, release.ErrNothingToRelease) {
		fmt.Fprintln(out, "Next suggested:     nothing to release (no feat, fix or perf since the last stable)")
	} else {
		return err
	}
	if hasPre && strings.HasPrefix(pre.Pre, "rc.") {
		fmt.Fprintf(out, "Promote with:       aval release promote  (%s -> %s)\n", pre.Tag(),
			release.Version{Major: pre.Major, Minor: pre.Minor, Patch: pre.Patch}.Tag())
	}
	return nil
}

func suggestedLevel(from, to release.Version) string {
	switch {
	case to.Major != from.Major:
		return "major"
	case to.Minor != from.Minor:
		return "minor"
	}
	return "patch"
}

var _ = os.Stdout
