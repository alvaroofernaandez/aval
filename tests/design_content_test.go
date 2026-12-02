package tests

import (
	"strings"
	"testing"
)

// What survives of the design tooling after the pipeline was retired: the
// plugin collision, the laws-of-ux skill, the aval shot lessons.

// bencium-innovative-ux-designer ships a description that is a word-for-word
// subset of frontend-design's: two skills competing for one pipeline step make
// the step ambiguous by construction.
func TestDesignCollidingPluginIsNotEnabled(t *testing.T) {
	v := repoSettings(t).EnabledPlugins["bencium-innovative-ux-designer@bencium-marketplace"]
	isTrue(t, "the bencium UX plugin is not enabled", v != true)
}

// Laws of UX is a frontend rule: the lesson injects the short form on a
// frontend edit and points at the full reference, which keeps all 30 laws.
func TestFrontendUXReferenceCarriesAll30Laws(t *testing.T) {
	ref := "config/claude/lessons/reference/laws-of-ux.md"
	mustHave(t, `~/\.claude/lessons/reference/laws-of-ux\.md`, read(t, "config/claude/lessons/frontend-ux.md"), "the lesson points at the reference")
	skill := read(t, ref)
	mustNotHave(t, `design-pipeline|aval design`, skill, "the reference names no retired pipeline")
	// A skill that quietly drops half of them drops the unglamorous ones (Postel,
	// Tesler, Parkinson): precisely the ones nobody applies from memory.
	laws := []string{"Aesthetic-Usability Effect", "Choice Overload", "Chunking", "Cognitive Bias", "Cognitive Load",
		"Doherty Threshold", "Fitts's Law", "Flow", "Goal-Gradient Effect", "Hick's Law", "Jakob's Law",
		"Law of Common Region", "Law of Proximity", "Law of Prägnanz", "Law of Similarity",
		"Law of Uniform Connectedness", "Mental Model", "Miller's Law", "Occam's Razor",
		"Paradox of the Active User", "Pareto Principle", "Parkinson's Law", "Peak-End Rule", "Postel's Law",
		"Selective Attention", "Serial Position Effect", "Tesler's Law", "Von Restorff Effect", "Working Memory",
		"Zeigarnik Effect"}
	eq(t, "the table lists 30 laws", 30, len(laws))
	var missing []string
	for _, l := range laws {
		if !strings.Contains(skill, l) {
			missing = append(missing, l)
		}
	}
	eq(t, "laws missing from the skill", "", strings.Join(missing, ", "))
}

// The path-scoped design lessons stay: they inject when a UI file is touched.
func TestDesignLessonsStillSayWhatMatters(t *testing.T) {
	for _, pair := range [][2]string{
		{"ui-visual-verification", "aval shot"}, {"ui-visual-verification", "not run"},
		{"ui-native-elements", "components/ui"}, {"ui-native-elements", "shadcn/ui"},
	} {
		mustContain(t, read(t, "config/claude/lessons/"+pair[0]+".md"), pair[1], "lesson "+pair[0]+" still says")
	}
}

// `aval shot` replaced shot.mjs and verify_overflow.mjs: no Node script and no
// Playwright left. The command itself is tested in internal/design/shot and
// cmd/aval; this guards that nothing points at the old files.
func TestDesignHasNoNodeRender(t *testing.T) {
	for _, f := range []string{
		"config/claude/lessons/ui-visual-verification.md", "config/claude/lessons/headless-browser.md",
		"config/opencode/AGENTS.md",
	} {
		src := read(t, f)
		isTrue(t, f+" does not point at shot.mjs", !strings.Contains(src, "shot.mjs"))
		isTrue(t, f+" does not use verify_overflow.mjs", !strings.Contains(src, "verify_overflow"))
	}
}
