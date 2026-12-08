package insights

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var sampleFiles = []File{
	{Path: "config/claude/lessons/insights-bash-exit-nonzero.md", Content: "---\ncommands:\n  - '^go\\b'\n---\nRun the check first.\n\n+ a line that starts with a plus\n"},
	{Path: "config/claude/lessons/insights-edit-edit-no-match.md", Content: "---\ntriggers:\n  - '**/*.go'\n---\nRe-read before editing.\n"},
}

func TestPatchRoundTrips(t *testing.T) {
	keys := []string{"error:Bash:exit-nonzero", "error:Edit:edit-no-match"}
	p, err := ParsePatch(BuildPatch(sampleFiles, keys))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Files, sampleFiles) || !reflect.DeepEqual(p.Keys, keys) {
		t.Errorf("round trip = %+v", p)
	}
}

func TestParsePatchRefusesAnythingButNewLessonFiles(t *testing.T) {
	good := BuildPatch(sampleFiles[:1], nil)
	bad := map[string]string{
		"other directory": strings.ReplaceAll(good, "config/claude/lessons/", "config/claude/"),
		"traversal":       strings.ReplaceAll(good, "config/claude/lessons/insights-bash", "config/claude/lessons/../../../x"),
		"not markdown":    strings.ReplaceAll(good, "exit-nonzero.md", "exit-nonzero.sh"),
		"modification":    strings.Replace(good, "new file mode 100644\n", "", 1),
		"short body":      strings.Replace(good, "@@ -0,0 +1,", "@@ -0,0 +1,99", 1),
		"extra file line": good + "diff --git a/x b/x\n",
		"empty":           "",
	}
	for name, p := range bad {
		if _, err := ParsePatch(p); !errors.Is(err, ErrBadPatch) {
			t.Errorf("%s: err = %v, want ErrBadPatch", name, err)
		}
	}
}

func TestPatchAppliesWithGitApplyCheck(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	patch := filepath.Join(t.TempDir(), "p.patch")
	if err := os.WriteFile(patch, []byte(BuildPatch(sampleFiles, []string{"error:Bash:exit-nonzero"})), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"apply", "--check", patch}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}
