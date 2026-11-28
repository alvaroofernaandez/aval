package release

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
)

var (
	// ErrNoNotes means a release has no notes file in one language.
	ErrNoNotes = errors.New("release notes missing")
	// ErrBadTag means the argument is not a vX.Y.Z[-rc.N|-beta.N] tag.
	ErrBadTag = errors.New("not a release tag")
	// ErrNoTable means a Mermaid diagram has no table for the release body.
	ErrNoTable = errors.New("mermaid diagram without a release-body-table")
)

// BodyInput is everything the release body is built from: the tag, the
// "owner/name" of its repository, the notes in both languages and GoReleaser's
// generated commit list (empty when there is none yet).
type BodyInput struct {
	Tag, Repo, EN, ES, Commits string
}

// NotesFiles returns the repo-relative notes files of a tag, English and
// Spanish. A prerelease uses the files of its base version.
func NotesFiles(tag string) (en, es string, err error) {
	v, err := Parse(tag)
	if err != nil || v.Tag() != tag {
		return "", "", fmt.Errorf("%w: %q", ErrBadTag, tag)
	}
	base := "docs/releases/" + Version{Major: v.Major, Minor: v.Minor, Patch: v.Patch}.Tag()
	return base + ".md", base + ".es.md", nil
}

// Body builds the GitHub release body the way the hand procedure did: the
// English notes, the Spanish notes, then the generated commit list folded in a
// <details>. Relative links and images become absolute and pinned to the tag,
// each Mermaid diagram becomes the table written after it, and a prerelease
// gets its own heading, label and NOTE.
func Body(in BodyInput) (string, error) {
	v, err := Parse(in.Tag)
	if err != nil || v.Tag() != in.Tag {
		return "", fmt.Errorf("%w: %q", ErrBadTag, in.Tag)
	}
	base := Version{Major: v.Major, Minor: v.Minor, Patch: v.Patch}.Tag()
	var parts []string
	for _, lang := range []struct{ name, text string }{{"en", in.EN}, {"es", in.ES}} {
		text, err := tablesForDiagrams(lang.text)
		if err != nil {
			return "", fmt.Errorf("%s notes: %w", lang.name, err)
		}
		if v.IsPre() {
			text = asPrerelease(text, in.Tag, base, v.Pre, lang.name)
		}
		parts = append(parts, strings.TrimRight(absoluteLinks(text, in.Repo, in.Tag), "\n"))
	}
	body := strings.Join(parts, "\n\n") + "\n"
	if commits := strings.Trim(in.Commits, "\n \t"); commits != "" {
		body += "\n<details><summary>All commits · Todos los commits</summary>\n\n" + commits + "\n\n</details>\n"
	}
	return body, nil
}

// A Mermaid fence plus the table that follows it in a hidden comment. The
// release page does not render Mermaid, so the table says the same.
var (
	diagramWithTable = regexp.MustCompile("(?s)```mermaid\n(?:[^`]|`[^`]|``[^`])*?\n```\n+<!-- release-body-table\n(.*?)\n-->")
	label            = regexp.MustCompile(`&nbsp;·&nbsp; (?:stable|estable) &nbsp;`)
)

func tablesForDiagrams(text string) (string, error) {
	text = diagramWithTable.ReplaceAllString(text, "$1")
	if strings.Contains(text, "```mermaid") {
		return "", ErrNoTable
	}
	return text, nil
}

// asPrerelease turns the stable notes of the base version into the body of one
// of its prereleases.
func asPrerelease(text, tag, base, pre, lang string) string {
	text = regexp.MustCompile(`(?m)^# `+regexp.QuoteMeta(base)+`[ \t]*$`).ReplaceAllString(text, "# "+tag)
	text = label.ReplaceAllString(text, "&nbsp;·&nbsp; prerelease &nbsp;")
	kind := strings.SplitN(pre, ".", 2)[0]
	note := prereleaseNote(lang, kind, base, tag)
	lines := strings.Split(text, "\n")
	at, end := -1, -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "> [!NOTE]" {
			at, end = i, i+1
			for end < len(lines) && strings.HasPrefix(lines[end], ">") {
				end++
			}
			break
		}
	}
	if at < 0 { // no callout to replace: it goes before the first section
		for i, l := range lines {
			if strings.HasPrefix(l, "## ") {
				at, end = i, i
				note += "\n"
				break
			}
		}
	}
	if at < 0 {
		return text + "\n\n" + note
	}
	return strings.Join(append(append(append([]string{}, lines[:at]...), strings.Split(note, "\n")...), lines[end:]...), "\n")
}

func prereleaseNote(lang, kind, base, tag string) string {
	if lang == "es" {
		what := "una versión candidata"
		if kind == "beta" {
			what = "una versión beta"
		}
		return fmt.Sprintf("> [!NOTE]\n> Esta es %s de %s (`%s`). Se publica en npm con la etiqueta `next` y aparece como prerelease en GitHub, así que puede cambiar antes de la versión estable. Lleva las mismas notas que la %s estable.", what, base, tag, base)
	}
	what := "a release candidate"
	if kind == "beta" {
		what = "a beta"
	}
	return fmt.Sprintf("> [!NOTE]\n> This is %s of %s (`%s`). It ships to npm under the `next` tag and is marked as a prerelease on GitHub, so it may change before the stable release. It carries the same notes as the stable %s.", what, base, tag, base)
}

var (
	mdTarget   = regexp.MustCompile(`\]\(([^)\s]+)`)
	attrTarget = regexp.MustCompile(`\b(src|srcset|href)="([^"]*)"`)
	imageExt   = map[string]bool{".svg": true, ".png": true, ".gif": true, ".jpg": true, ".jpeg": true, ".webp": true}
)

// absoluteLinks rewrites every repo-relative link and image, resolved from
// docs/releases/, to an absolute URL pinned to the tag. Fenced code stays as is.
func absoluteLinks(text, repo, tag string) string {
	fix := func(target string) string { return absoluteTarget(target, repo, tag) }
	lines := strings.Split(text, "\n")
	fenced := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		l = mdTarget.ReplaceAllStringFunc(l, func(m string) string { return "](" + fix(m[2:]) })
		l = attrTarget.ReplaceAllStringFunc(l, func(m string) string {
			sub := attrTarget.FindStringSubmatch(m)
			if sub[1] != "srcset" {
				return sub[1] + `="` + fix(sub[2]) + `"`
			}
			cands := strings.Split(sub[2], ",")
			for j, c := range cands {
				if f := strings.Fields(c); len(f) > 0 {
					cands[j] = strings.Replace(c, f[0], fix(f[0]), 1)
				}
			}
			return `srcset="` + strings.Join(cands, ",") + `"`
		})
		lines[i] = l
	}
	return strings.Join(lines, "\n")
}

func absoluteTarget(target, repo, tag string) string {
	if target == "" || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "/") || strings.Contains(strings.SplitN(target, "/", 2)[0], ":") {
		return target
	}
	file, frag, _ := strings.Cut(target, "#")
	resolved := path.Join("docs/releases", file)
	if strings.HasPrefix(resolved, "..") {
		return target
	}
	if imageExt[strings.ToLower(path.Ext(resolved))] {
		return fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s", repo, tag, resolved)
	}
	out := fmt.Sprintf("https://github.com/%s/blob/%s/%s", repo, tag, resolved)
	if frag != "" {
		out += "#" + frag
	}
	return out
}
