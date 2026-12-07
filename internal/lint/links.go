package lint

import (
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"strings"
)

var (
	inlineLinkRe = regexp.MustCompile(`\]\(\s*(<[^>]*>|[^)\s]*)`)
	refDefRe     = regexp.MustCompile(`^\s{0,3}\[[^\]]+\]:\s*(<[^>]*>|\S+)`)
	codeSpanRe   = regexp.MustCompile("`[^`]*`")
	schemeRe     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
)

// isFence says whether a line opens or closes a fenced code block.
func isFence(line string) bool {
	t := strings.TrimLeft(line, " \t")
	return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}

// checkLinks: a relative link in a Markdown file must point at a file or
// folder that exists. Anchors (the #fragment is not looked up), URLs, links
// inside code and template files are not checked.
func checkLinks(in Input) ([]Finding, int) {
	// Templates (template.md, SKILL-TEMPLATE.md) hold placeholder links for
	// the file they will become, so they are not documents to check.
	files := in.match(func(p string) bool {
		return strings.HasSuffix(p, ".md") && !strings.Contains(strings.ToLower(path.Base(p)), "template")
	})
	var out []Finding
	for _, p := range files {
		b, bad := in.read(p)
		if bad != nil {
			out = append(out, bad...)
			continue
		}
		fenced := false
		for i, line := range strings.Split(string(b), "\n") {
			if isFence(line) {
				fenced = !fenced
				continue
			}
			if fenced {
				continue
			}
			line = codeSpanRe.ReplaceAllString(line, "")
			var targets []string
			for _, m := range inlineLinkRe.FindAllStringSubmatch(line, -1) {
				targets = append(targets, m[1])
			}
			if m := refDefRe.FindStringSubmatch(line); m != nil {
				targets = append(targets, m[1])
			}
			for _, raw := range targets {
				raw = strings.TrimSuffix(strings.TrimPrefix(raw, "<"), ">")
				if !linkResolves(in.FS, p, raw) {
					out = append(out, Finding{Path: p, Line: i + 1, Ref: raw, Message: "broken link " + raw})
				}
			}
		}
	}
	return out, len(files)
}

// linkResolves is true for targets that are not local files and for local
// ones that exist. A leading slash means the root of the linted folder.
func linkResolves(fsys fs.FS, from, target string) bool {
	t, _, _ := strings.Cut(target, "#")
	t, _, _ = strings.Cut(t, "?")
	if t == "" || schemeRe.MatchString(t) {
		return true
	}
	if u, err := url.PathUnescape(t); err == nil {
		t = u
	}
	if strings.HasPrefix(t, "/") {
		t = path.Clean(strings.TrimLeft(t, "/"))
	} else {
		t = path.Join(path.Dir(from), t)
	}
	if !fs.ValidPath(t) {
		return false
	}
	_, err := fs.Stat(fsys, t)
	return err == nil
}
