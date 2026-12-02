package tests

import "testing"

// The shared agent rules carry the lean-code ladder and TDD of what is
// necessary (odd/tasks/harness-slimming.md, T5 and T6).
func TestSharedRulesCarryLeanCodeAndNecessaryTDD(t *testing.T) {
	text := read(t, "config/claude/CLAUDE.md")
	for what, re := range map[string]string{
		"a writing-code section":               `(?m)^## Writing code$`,
		"the ladder starts with need":          `(?i)does it need to exist`,
		"never cut the safety work":            `(?i)never cut validation`,
		"the closing note of what was skipped": `(?i)what you skipped`,
		"TDD of what is necessary":             `(?m)^## TDD of what is necessary$`,
		"the no-test escape is named":          `(?i)No test: <`,
	} {
		mustHave(t, re, text, what)
	}
	mustNotHave(t, `MANDATORY, every project`, text, "the old blanket TDD heading")
}
