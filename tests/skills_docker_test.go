package tests

import (
	"testing"
)

// The docker-build-optimized catalog skill. The Kiri and cleanup skills live in
// the private layer, and the cleanup command itself is covered by Go tests
// (internal/devops/dockerclean). Kiri replaced OrbStack (which replaced Colima)
// on 2026-11-17: no skill may instruct starting either of them.

// skill reads a skill the installer distributes (skills/) or one a project opts
// into (catalog/skills/).
func skill(t *testing.T, name string) string {
	if exists(p("catalog", "skills", name, "SKILL.md")) {
		return read(t, "catalog/skills/"+name+"/SKILL.md")
	}
	return read(t, "skills/"+name+"/SKILL.md")
}

func TestDockerBuildSkillHasValidFrontmatterAndNamesNoRetiredRuntime(t *testing.T) {
	const s = "docker-build-optimized"
	f := skill(t, s)
	mustHave(t, `^name: `+s+`$`, f, s+": frontmatter name matches dir")
	mustHave(t, `^description: ".+"$`, f, s+": description is one quoted line")
	// Colima/OrbStack may only be named as something to detect or refuse,
	// never as a runtime to use.
	mustNotHave(t, `(?i)(colima start|brew install colima|--context colima|brew install --cask orbstack|orb start|orbctl start|--context orbstack|context use orbstack)`,
		f, s+": instructs to start/install Colima or OrbStack")
	mustNotHave(t, `orbctl`, f, s+": orbctl invocation")
}

func TestDockerBuildSkillContent(t *testing.T) {
	mustContain(t, skill(t, "docker-build-optimized"), "image inspect -f '{{.Architecture}}'",
		"docker-build-optimized verifies the image architecture")
	isTrue(t, "the Kiri and cleanup skills left the repo", !exists(p("skills/kiri-docker")) && !exists(p("skills/kiri-health")) &&
		!exists(p("skills/docker-space-optimizer")) && !exists(p("skills/mac-disk-cleanup")))
}
