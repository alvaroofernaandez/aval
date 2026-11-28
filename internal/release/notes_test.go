package release

import (
	"errors"
	"strings"
	"testing"
)

const repo = "o/r"

const enNotes = "<div align=\"center\">\n\n" +
	"<picture>\n  <source media=\"(prefers-color-scheme: dark)\" srcset=\"../assets/w-dark.svg\">\n" +
	"  <img src=\"../assets/w-light.svg\" alt=\"aval\" width=\"220\">\n</picture>\n\n" +
	"# v1.2.0\n\n2026-01-01 &nbsp;·&nbsp; stable &nbsp;·&nbsp; **English** &nbsp;·&nbsp; [Español](v1.2.0.es.md)\n\n</div>\n\n" +
	"> [!NOTE]\n> This is the first stable release of the line.\n\n" +
	"## Flow\n\n![demo](../assets/demo.gif)\n\nSee [ADR](../adr/0007-x.md#why) and [log](../../CHANGELOG.md) and [site](https://example.com/a.md) and [top](#flow).\n\n" +
	"```mermaid\nflowchart LR\n  A --> B\n```\n<!-- release-body-table\n| 1 | 2 |\n| :-- | :-- |\n| A | B |\n-->\n\n" +
	"```sh\necho \"](../adr/keep.md)\"\n```\n"

const esNotes = "# v1.2.0\n\n2026-01-01 &nbsp;·&nbsp; estable &nbsp;·&nbsp; [English](v1.2.0.md) &nbsp;·&nbsp; **Español**\n\n" +
	"> [!NOTE]\n> Esta es la primera versión estable de la línea.\n\n" +
	"```mermaid\nflowchart LR\n  A --> B\n```\n<!-- release-body-table\n| 1 | 2 |\n| :-- | :-- |\n| A | B |\n-->\n"

func build(t *testing.T, tag, en, es, commits string) string {
	t.Helper()
	got, err := Body(BodyInput{Tag: tag, Repo: repo, EN: en, ES: es, Commits: commits})
	if err != nil {
		t.Fatalf("Body(%s): %v", tag, err)
	}
	return got
}

func TestBodyStableOrderAndDetails(t *testing.T) {
	got := build(t, "v1.2.0", enNotes, esNotes, "## Changelog\n\n* abc feat: x\n")
	iEN := strings.Index(got, "**English**")
	iES := strings.Index(got, "**Español**")
	iDet := strings.Index(got, "<details><summary>All commits · Todos los commits</summary>")
	if !(0 <= iEN && iEN < iES && iES < iDet) {
		t.Fatalf("order EN %d, ES %d, details %d:\n%s", iEN, iES, iDet, got)
	}
	if !strings.HasSuffix(got, "* abc feat: x\n\n</details>\n") {
		t.Errorf("body must end with the commit list closed in </details>:\n%s", got)
	}
	if !strings.Contains(got, "\n# v1.2.0\n") || !strings.Contains(got, "stable &nbsp;") {
		t.Errorf("a stable body keeps its heading and label")
	}
}

func TestBodyRewritesLinksAndImagesToTheTag(t *testing.T) {
	got := build(t, "v1.2.0", enNotes, esNotes, "x")
	for _, want := range []string{
		`srcset="https://raw.githubusercontent.com/o/r/v1.2.0/docs/assets/w-dark.svg"`,
		`src="https://raw.githubusercontent.com/o/r/v1.2.0/docs/assets/w-light.svg"`,
		`![demo](https://raw.githubusercontent.com/o/r/v1.2.0/docs/assets/demo.gif)`,
		`[ADR](https://github.com/o/r/blob/v1.2.0/docs/adr/0007-x.md#why)`,
		`[log](https://github.com/o/r/blob/v1.2.0/CHANGELOG.md)`,
		`[Español](https://github.com/o/r/blob/v1.2.0/docs/releases/v1.2.0.es.md)`,
		`[English](https://github.com/o/r/blob/v1.2.0/docs/releases/v1.2.0.md)`,
		`[site](https://example.com/a.md)`,
		`[top](#flow)`,
		"echo \"](../adr/keep.md)\"", // inside a code fence: untouched
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, `"../assets/`) {
		t.Errorf("a relative image path is left")
	}
}

func TestBodyReplacesMermaidWithItsTable(t *testing.T) {
	got := build(t, "v1.2.0", enNotes, esNotes, "x")
	if strings.Contains(got, "mermaid") || strings.Contains(got, "release-body-table") {
		t.Errorf("diagram or marker left in the body:\n%s", got)
	}
	if strings.Count(got, "| A | B |") != 2 {
		t.Errorf("want one table per diagram (2), body:\n%s", got)
	}
}

func TestBodyMermaidWithoutTableFails(t *testing.T) {
	bare := strings.Replace(enNotes, "<!-- release-body-table\n| 1 | 2 |\n| :-- | :-- |\n| A | B |\n-->\n", "", 1)
	_, err := Body(BodyInput{Tag: "v1.2.0", Repo: repo, EN: bare, ES: esNotes})
	if !errors.Is(err, ErrNoTable) {
		t.Fatalf("err = %v, want ErrNoTable", err)
	}
}

func TestBodyEveryDiagramNeedsItsOwnTable(t *testing.T) {
	// Only the second diagram has a table: the first must not borrow it.
	diagram := "```mermaid\nflowchart LR\n  A --> B\n```\n"
	table := "<!-- release-body-table\n| A | B |\n-->\n"
	_, err := Body(BodyInput{Tag: "v1.2.0", Repo: repo, EN: diagram + "\ntext\n\n" + diagram + table, ES: esNotes})
	if !errors.Is(err, ErrNoTable) {
		t.Fatalf("err = %v, want ErrNoTable", err)
	}
}

func TestBodyPrerelease(t *testing.T) {
	got := build(t, "v1.2.0-rc.3", enNotes, esNotes, "x")
	for _, want := range []string{
		"\n# v1.2.0-rc.3\n", "prerelease &nbsp;·&nbsp; **English**", "prerelease &nbsp;·&nbsp; [English]",
		"> [!NOTE]\n> This is a release candidate of v1.2.0 (`v1.2.0-rc.3`)",
		"> [!NOTE]\n> Esta es una versión candidata de v1.2.0 (`v1.2.0-rc.3`)",
		"blob/v1.2.0-rc.3/docs/adr/0007-x.md",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "first stable release") || strings.Contains(got, "primera versión estable") {
		t.Errorf("the stable NOTE must be replaced in a prerelease")
	}
	if strings.Count(got, "[!NOTE]") != 2 {
		t.Errorf("one NOTE per language, got %d", strings.Count(got, "[!NOTE]"))
	}
	beta := build(t, "v1.2.0-beta.1", enNotes, esNotes, "x")
	if !strings.Contains(beta, "This is a beta of v1.2.0") {
		t.Errorf("a beta says beta:\n%s", beta)
	}
}

func TestBodyWithoutCommitsHasNoDetails(t *testing.T) {
	if got := build(t, "v1.2.0", enNotes, esNotes, " \n"); strings.Contains(got, "<details>") {
		t.Errorf("no commits, no details:\n%s", got)
	}
}

func TestBodyBadTag(t *testing.T) {
	for _, tag := range []string{"", "1.2.0", "v1.2", "main"} {
		if _, err := Body(BodyInput{Tag: tag, Repo: repo, EN: enNotes, ES: esNotes}); !errors.Is(err, ErrBadTag) {
			t.Errorf("tag %q: err = %v, want ErrBadTag", tag, err)
		}
	}
}

func TestNotesFilesUseTheBaseVersion(t *testing.T) {
	for tag, base := range map[string]string{"v0.3.0": "v0.3.0", "v0.3.0-rc.11": "v0.3.0", "v1.0.0-beta.2": "v1.0.0"} {
		en, es, err := NotesFiles(tag)
		if err != nil || en != "docs/releases/"+base+".md" || es != "docs/releases/"+base+".es.md" {
			t.Errorf("%s: %q %q %v", tag, en, es, err)
		}
	}
	if _, _, err := NotesFiles("nope"); !errors.Is(err, ErrBadTag) {
		t.Errorf("err = %v, want ErrBadTag", err)
	}
}
