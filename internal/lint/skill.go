package lint

import (
	"path"
	"regexp"
	"strings"
)

var keyRe = regexp.MustCompile(`^([A-Za-z0-9_-]+):[ \t]*(.*)$`)

type field struct {
	value string
	line  int
}

// frontmatter reads the top-level keys of a leading `---` block. Block
// scalars (`>`, `|`) take the indented lines that follow as their value.
// ok is false when the block is missing or never closed.
func frontmatter(src string) (fields map[string]field, ok bool) {
	ls := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	if len(ls) == 0 || strings.TrimRight(ls[0], " \t") != "---" {
		return nil, false
	}
	end := -1
	for i := 1; i < len(ls); i++ {
		if strings.TrimRight(ls[i], " \t") == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return nil, false
	}
	fields = map[string]field{}
	for i := 1; i < end; i++ {
		m := keyRe.FindStringSubmatch(ls[i])
		if m == nil {
			continue
		}
		v := strings.TrimSpace(m[2])
		if v == "" || strings.Trim(v, ">|+-") == "" {
			v = ""
			for j := i + 1; j < end && (ls[j] == "" || ls[j][0] == ' ' || ls[j][0] == '\t'); j++ {
				v += strings.TrimSpace(ls[j])
			}
		}
		fields[m[1]] = field{strings.Trim(v, `"'`), i + 1}
	}
	return fields, true
}

// checkSkills: every SKILL.md opens with a frontmatter block that has a name
// equal to its folder and a description.
func checkSkills(in Input) ([]Finding, int) {
	files := in.named("SKILL.md")
	var out []Finding
	for _, p := range files {
		b, bad := in.read(p)
		if bad != nil {
			out = append(out, bad...)
			continue
		}
		fm, ok := frontmatter(string(b))
		if !ok {
			out = append(out, Finding{Path: p, Line: 1, Ref: "frontmatter", Message: "missing or unclosed --- frontmatter block"})
			continue
		}
		for _, key := range []string{"name", "description"} {
			f, has := fm[key]
			switch {
			case !has:
				out = append(out, Finding{Path: p, Line: 1, Ref: key, Message: "frontmatter has no " + key})
			case f.value == "":
				out = append(out, Finding{Path: p, Line: f.line, Ref: key, Message: key + " is empty"})
			}
		}
		if n, has := fm["name"]; has && n.value != "" && n.value != path.Base(path.Dir(p)) {
			out = append(out, Finding{Path: p, Line: n.line, Ref: n.value, Message: "name " + n.value + " differs from the folder " + path.Base(path.Dir(p))})
		}
	}
	return out, len(files)
}
