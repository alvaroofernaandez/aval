package tests

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const commandsDir = "config/claude/commands"

// command returns the text of a slash command file, or fails the test when
// the file is missing.
func command(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRootDir(t), commandsDir, name+".md"))
	if err != nil {
		t.Errorf("/%s is missing: %v", name, err)
		return ""
	}
	return string(b)
}

func repoRootDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(wd)
}

func matches(t *testing.T, name, text string, patterns ...string) {
	t.Helper()
	for _, p := range patterns {
		// A space in a pattern matches a line wrap too.
		if !regexp.MustCompile(`(?ims)` + strings.ReplaceAll(p, " ", `\s+`)).MatchString(text) {
			t.Errorf("/%s does not say %q", name, p)
		}
	}
}

func TestWorkflowCommandsHaveFrontmatter(t *testing.T) {
	for _, name := range []string{"changelog", "deps", "migrate", "standup"} {
		text := command(t, name)
		matches(t, name, text, `\A---\ndescription: [^\n]{20,}\n(argument-hint: [^\n]+\n)?---\n`)
	}
}

func TestWorkflowCommandsAreLinked(t *testing.T) {
	matches(t, "manifest", read(t, "install.manifest"), `^config/claude/commands\s+\.claude/commands$`)
}

func TestWorkflowCommandsAddNoShellOrPython(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(repoRootDir(t), commandsDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") && filepath.Ext(e.Name()) != ".md" {
			t.Errorf("%s: only Markdown belongs in the commands folder", e.Name())
		}
	}
	for _, name := range []string{"changelog", "deps", "migrate", "standup"} {
		if strings.Contains(command(t, name), "#!") {
			t.Errorf("/%s embeds a script", name)
		}
	}
}

func TestChangelogGroupsByTypeAndWritesOnlyAfterApproval(t *testing.T) {
	text := command(t, "changelog")
	matches(t, "changelog", text,
		`since the last tag`,
		`feat.*fix`,
		`propose`,
		`do not (write|edit)[^.]*until[^.]*approv`,
	)
}

func TestDepsUpdatesOneAtATimeAndStopsAtTheFirstFailure(t *testing.T) {
	text := command(t, "deps")
	matches(t, "deps", text,
		`one dependency at a time`,
		`never (batch|bulk|update more than one)`,
		`run the tests after each`,
		`stop at the first failure`,
		`revert only that dependency`,
		`commit[^.]*that dependency`,
	)
}

func TestMigrateNeedsARollbackPlanAndALocalFirstRun(t *testing.T) {
	text := command(t, "migrate")
	plan := strings.Index(strings.ToLower(text), "rollback plan")
	gen := strings.Index(strings.ToLower(text), "generate the migration")
	if plan < 0 || gen < 0 || plan > gen {
		t.Errorf("/migrate must ask for the rollback plan (at %d) before it generates the migration (at %d)", plan, gen)
	}
	matches(t, "migrate", text,
		`no rollback plan[^.]*(stop|do not generate)`,
		`apply[^.]*locally first`,
		`test the rollback`,
		`never[^.]*production`,
	)
}

func TestMigrateRefusesANonLocalDatabaseWithoutConfirmation(t *testing.T) {
	matches(t, "migrate", command(t, "migrate"),
		`non-local`,
		`localhost`,
		`refuse[^.]*non-local[^.]*unless[^.]*confirm`,
		`explicit confirmation`,
	)
}

func TestStandupReadsTheLocalReportAndWritesNothing(t *testing.T) {
	matches(t, "standup", command(t, "standup"),
		"`aval standup --json`",
		`odd/tasks`,
		`notes`,
		`read-only`,
		`at most \d+ lines`,
	)
}
