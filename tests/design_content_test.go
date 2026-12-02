package tests

import (
	"regexp"
	"strconv"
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

// The gate can demand the line; only the skill makes the line mean something.
func TestDesignLawsOfUXSkillCarriesAll30Laws(t *testing.T) {
	skill := read(t, "skills/laws-of-ux/SKILL.md")
	mustHave(t, `^name: laws-of-ux$`, skill, "the skill declares frontmatter name")
	mustHave(t, `^description:`, skill, "the skill declares frontmatter description")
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

// descLen is the length of the (possibly folded) frontmatter description.
func descLen(text string) int {
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return 0
	}
	var parts []string
	in := false
	for _, l := range lines[1:] {
		if l == "---" {
			break
		}
		if strings.HasPrefix(l, "description:") {
			in = true
			l = regexp.MustCompile(`^description:[ >]*`).ReplaceAllString(l, "")
		} else if in && regexp.MustCompile(`^[a-z-]+:`).MatchString(l) {
			break
		}
		if in {
			parts = append(parts, l)
		}
	}
	return len(strings.TrimSpace(regexp.MustCompile(`\s+`).ReplaceAllString(strings.Join(parts, " "), " ")))
}

// Skills this repo owns keep their trigger words in <= 220 chars.
func TestDesignOwnSkillDescriptionsStayShort(t *testing.T) {
	for _, sk := range []string{"laws-of-ux"} {
		n := descLen(read(t, "skills/"+sk+"/SKILL.md"))
		isTrue(t, sk+" description stays under 220 chars (is "+strconv.Itoa(n)+")", n > 0 && n <= 220)
	}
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
