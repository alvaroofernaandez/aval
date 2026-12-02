package tests

import (
	"encoding/json"
	"testing"
)

// Skills and plugins retired on 2026-12-02 (odd/tasks/harness-slimming.md): no
// calls in 30 days, or project-specific tooling that does not belong in the
// global harness. They must not come back through skills/ or the settings.

var retiredSkills = []string{
	"repo-prep", "design-refactor", "tailwind-4", "zod-4", "ai-sdk-5",
	"architecture-evidence", "laws-of-ux",
}

var retiredPlugins = []string{
	"bencium-innovative-ux-designer@bencium-marketplace",
	"claude-security@claude-plugins-official",
	"session-report@claude-plugins-official",
}

func TestRetiredSkillsAndPluginsStayGone(t *testing.T) {
	var doc struct {
		SkillOverrides map[string]string          `json:"skillOverrides"`
		Marketplaces   map[string]json.RawMessage `json:"extraKnownMarketplaces"`
	}
	if err := json.Unmarshal([]byte(read(t, "config/claude/settings.json")), &doc); err != nil {
		t.Fatal(err)
	}
	s := repoSettings(t)
	for _, sk := range retiredSkills {
		isTrue(t, sk+" is not in skills/", !exists(p("skills", sk)))
		_, ok := doc.SkillOverrides[sk]
		isTrue(t, sk+" has no skillOverride", !ok)
	}
	for _, pl := range retiredPlugins {
		_, ok := s.EnabledPlugins[pl]
		isTrue(t, pl+" is not declared", !ok)
	}
	_, ok := doc.Marketplaces["bencium-marketplace"]
	isTrue(t, "the bencium marketplace is not declared", !ok)
}
