package tests

import (
	"path/filepath"
	"strings"
	"testing"
)

// The generic engineering standards ship to every aval user through skills/
// (the manifest fans every directory under skills/ out to each agent). These
// guards keep the two skills loadable, installed, complete, and free of this
// repository's own paths, which mean nothing in a user's project.

var distributedStandards = []string{"aval-tdd", "aval-work-units", "aval-pr"}

func TestDistributedSkillsAreFannedOutByTheManifest(t *testing.T) {
	m := parseManifest(read(t, "install.manifest"))
	eq(t, "the skills group fans out the whole skills/ directory", "skills", m.fanoutSource)
	for _, s := range distributedStandards {
		isTrue(t, s+" has a SKILL.md for the fan-out to link", exists(p("skills", s, "SKILL.md")))
	}
}

func TestDistributedStrictTddCarriesTheTestingChecklist(t *testing.T) {
	text := read(t, "skills/aval-tdd/SKILL.md")
	for what, re := range map[string]string{
		"levels, with one real-process smoke per entry point": `(?i)real-process smoke`,
		"error identity, not text":                            `errors\.Is`,
		"user-facing text pinned in one place":                `(?i)one place`,
		"no fixed sleeps":                                     `(?i)no fixed sleeps`,
		"the flake protocol":                                  `(?i)flake protocol`,
		"the differential check":                              `(?i)differential check`,
		"the output contract":                                 `(?i)output contract`,
		"skipped is not passed":                               `(?i)skipped is not passed`,
		"changes that need no new test":                       `(?i)no new test is needed`,
		"a skipped test is reported with its reason":          `(?i)No test: <`,
		"affected tests before the full suite":                `(?i)tests affected by the change`,
	} {
		mustHave(t, re, text, "aval-tdd: "+what)
	}
}

func TestDistributedStandardsNameNoAvalInternals(t *testing.T) {
	for _, s := range distributedStandards {
		files, _ := filepath.Glob(p("skills", s, "*.md"))
		refs, _ := filepath.Glob(p("skills", s, "references", "*.md"))
		for _, f := range append(files, refs...) {
			rel, _ := filepath.Rel(repo, f)
			text := read(t, rel)
			for _, bad := range []string{"AVAL_TEST_REPO", "internal/", "cmd/aval", "aval-dev-testing", "aval-dev-architecture"} {
				if strings.Contains(text, bad) {
					t.Errorf("%s names the aval-internal %q", rel, bad)
				}
			}
		}
	}
}

func TestDistributedStandardsStayCompact(t *testing.T) {
	const maxBytes = 9000
	for _, s := range distributedStandards {
		n := len(read(t, "skills/"+s+"/SKILL.md"))
		isTrue(t, s+" stays under "+itoa(maxBytes)+" B (is "+itoa(n)+" B)", n <= maxBytes)
	}
}

// The issue and PR specs are written for agents first: the same fixed sections
// in the skill's templates, and one label axis each for type, area, size, status.
func TestAvalPrShipsAgentFirstTemplatesAndLabels(t *testing.T) {
	for _, tpl := range []string{"issue", "pr"} {
		text := read(t, "skills/aval-pr/templates/"+tpl+".md")
		last := -1
		for _, h := range []string{"## Goal", "## Scope", "## Acceptance criteria", "## Files", "## Test plan", "## Out of scope"} {
			i := strings.Index(text, h)
			isTrue(t, tpl+" template has "+h+" after the previous section", i > last)
			last = i
		}
	}
	skillText := read(t, "skills/aval-pr/SKILL.md")
	for _, axis := range []string{"`type:`", "`area:`", "`size:`", "`status:`"} {
		mustContain(t, skillText, axis, "aval-pr label axis "+axis)
	}
	for _, s := range []string{"aval-pr", "aval-work-units"} {
		f := read(t, "skills/"+s+"/SKILL.md")
		mustHave(t, `^name: `+s+`$`, f, s+": frontmatter name matches dir")
		mustHave(t, `^description: ".+"$`, f, s+": description is one quoted line")
	}
	for _, gone := range []string{"issue-creation-pro", "branch-pr", "prs-pro", "work-unit-commits", "chained-pr"} {
		isTrue(t, gone+" was replaced by aval-pr and aval-work-units", !exists(p("skills", gone)))
	}
}

// One name pattern: what aval distributes is aval-<name>, what the repo uses
// to develop itself is aval-dev-<name>. skills/_shared is a helper dir, not a skill.
func TestSkillNamesFollowOnePattern(t *testing.T) {
	for _, d := range subdirs(t, "skills") {
		if d == "_shared" {
			continue
		}
		isTrue(t, "skills/"+d+" starts with aval-", strings.HasPrefix(d, "aval-"))
	}
	for _, d := range subdirs(t, ".claude/skills") {
		isTrue(t, ".claude/skills/"+d+" starts with aval-dev-", strings.HasPrefix(d, "aval-dev-"))
	}
}
