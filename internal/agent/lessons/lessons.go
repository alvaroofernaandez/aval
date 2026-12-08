// Package lessons implements `aval hook lessons`, a PreToolUse hook that puts
// a short lesson into the model's context only when the tool call it is about
// to make matches the lesson's declared triggers.
//
// A lesson is a markdown file whose frontmatter lists `triggers:` (path globs,
// matched against the file an Edit/Write/NotebookEdit is about to touch) and/or
// `commands:` (regexes, matched against a Bash command). Rules that only matter
// near certain files then cost nothing the rest of the time, instead of riding
// in the always-on instructions on every turn.
//
// The hook is on the hot path of every edit, so it does the least possible:
// one small stdin read, a directory listing, and silence on no match. It never
// blocks: every failure degrades to printing nothing.
package lessons

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxBody is the longest lesson body that is injected, in runes (characters,
// not bytes).
const MaxBody = 1200

// Options configures Run. Everything is a parameter so tests use temp dirs.
type Options struct {
	// Dir holds the lesson *.md files (default ~/.claude/lessons).
	Dir string
	// StateDir holds the per-session dedupe files.
	StateDir string
}

// Lesson is one parsed lesson file.
type Lesson struct {
	Name     string
	Triggers []*regexp.Regexp
	Commands []*regexp.Regexp
	Body     string
	// Paths and CommandSrc are the triggers as written in the file.
	Paths      []string
	CommandSrc []string
}

type payload struct {
	SessionID string `json:"session_id"`
	ToolName  string `json:"tool_name"`
	ToolInput struct {
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
		Command      string `json:"command"`
	} `json:"tool_input"`
}

// target is the file the tool call is about to touch.
func (p payload) target() string {
	if p.ToolInput.FilePath != "" {
		return p.ToolInput.FilePath
	}
	return p.ToolInput.NotebookPath
}

// Run reads one PreToolUse payload from in and writes the hook response, if
// any, to out. It never returns a reason to block, and returns an error only
// for a failed write to out.
func Run(in io.Reader, out io.Writer, opt Options) error {
	raw, err := io.ReadAll(io.LimitReader(in, 1<<20))
	if err != nil || len(raw) == 0 {
		return nil
	}
	var p payload
	if json.Unmarshal(raw, &p) != nil {
		return nil
	}
	path := p.target()
	if path == "" && p.ToolInput.Command == "" {
		return nil
	}

	all := Load(opt.Dir)
	var hits []Lesson
	for _, l := range all {
		if l.Matches(path, p.ToolInput.Command) {
			hits = append(hits, l)
		}
	}
	if len(hits) == 0 {
		return nil
	}

	hits = unseen(hits, opt.StateDir, p.SessionID)
	if len(hits) == 0 {
		return nil
	}

	var b strings.Builder
	for i, l := range hits {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("[lesson: " + l.Name + "]\n" + l.Body)
	}
	resp := map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName":     "PreToolUse",
		"additionalContext": b.String(),
	}}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	return enc.Encode(resp)
}

// Matches reports whether a tool call on path or command fires the lesson. The
// hook and `aval lesson test` both decide through it.
func (l Lesson) Matches(path, command string) bool {
	if path != "" {
		p := filepath.ToSlash(path)
		for _, re := range l.Triggers {
			if re.MatchString(p) {
				return true
			}
		}
	}
	if command != "" {
		for _, re := range l.Commands {
			if re.MatchString(command) {
				return true
			}
		}
	}
	return false
}

// Load parses every lesson in dir, sorted by file name. A file without
// frontmatter triggers, or an unparsable one, is skipped, never fatal.
func Load(dir string) []Lesson {
	if dir == "" {
		return nil
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Lesson
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		if l, ok := Parse(strings.TrimSuffix(e.Name(), ".md"), string(b)); ok {
			out = append(out, l)
		}
	}
	return out
}

// Parse reads one lesson. ok is false when the file has no frontmatter or
// declares no usable trigger. The body is cut at MaxBody runes.
func Parse(name, src string) (Lesson, bool) {
	spec, ok := ParseSpec(src)
	if !ok {
		return Lesson{}, false
	}
	l := Lesson{Name: name}
	for _, g := range spec.Paths {
		if re, err := regexp.Compile(globRegexp(g)); err == nil {
			l.Triggers = append(l.Triggers, re)
			l.Paths = append(l.Paths, g)
		}
	}
	for _, c := range spec.Commands {
		if re, err := regexp.Compile(c); err == nil {
			l.Commands = append(l.Commands, re)
			l.CommandSrc = append(l.CommandSrc, c)
		}
	}
	if len(l.Triggers) == 0 && len(l.Commands) == 0 {
		return Lesson{}, false
	}
	l.Body = cutRunes(spec.Body, MaxBody)
	return l, true
}

// ParseSpec reads the frontmatter triggers and the whole body as written, with
// no compiling and no cut, so Validate can judge what the file really holds.
// ok is false when there is no frontmatter.
func ParseSpec(src string) (Spec, bool) {
	front, body, ok := splitFrontmatter(src)
	if !ok {
		return Spec{}, false
	}
	var s Spec
	key := ""
	for _, ln := range front {
		t := strings.TrimSpace(ln)
		switch {
		case t == "" || strings.HasPrefix(t, "#"):
		case strings.HasSuffix(t, ":") && !strings.HasPrefix(t, "-"):
			key = strings.TrimSuffix(t, ":")
		case strings.HasPrefix(t, "- ") || t == "-":
			v := unquote(strings.TrimSpace(strings.TrimPrefix(t, "-")))
			if v == "" {
				continue
			}
			switch key {
			case "triggers":
				s.Paths = append(s.Paths, v)
			case "commands":
				s.Commands = append(s.Commands, v)
			}
		default:
			key = ""
		}
	}
	s.Body = body
	return s, true
}

// splitFrontmatter returns the lines between the opening and closing `---` and
// the trimmed text after them. ok is false without both fences.
func splitFrontmatter(src string) (front []string, body string, ok bool) {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	if strings.TrimSpace(lines[0]) != "---" {
		return nil, "", false
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return lines[1:i], strings.TrimSpace(strings.Join(lines[i+1:], "\n")), true
		}
	}
	return nil, "", false
}

// cutRunes returns s cut to at most n runes.
func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	i := 0
	for ; n > 0; n-- {
		_, w := utf8.DecodeRuneInString(s[i:])
		i += w
	}
	return s[:i]
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}

// globRegexp turns a path glob into a regexp anchored at a directory boundary
// on the left (so `src/**/*.css` matches `/p/src/a/b.css`) and at the end.
//
//	**/  any number of directories    **  anything    *  within a segment
//	?    one character                {a,b}  alternatives
func globRegexp(glob string) string {
	var b strings.Builder
	b.WriteString(`(?:^|/)`)
	braces := 0
	runes := []rune(glob)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch c {
		case '*':
			if i+1 < len(runes) && runes[i+1] == '*' {
				i++
				if i+1 < len(runes) && runes[i+1] == '/' {
					i++
					b.WriteString(`(?:.*/)?`)
				} else {
					b.WriteString(`.*`)
				}
			} else {
				b.WriteString(`[^/]*`)
			}
		case '?':
			b.WriteString(`[^/]`)
		case '{':
			braces++
			b.WriteString(`(?:`)
		case '}':
			if braces > 0 {
				braces--
				b.WriteString(`)`)
			} else {
				b.WriteString(`\}`)
			}
		case ',':
			if braces > 0 {
				b.WriteString(`|`)
			} else {
				b.WriteString(`,`)
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	// An unclosed brace still yields a valid regexp instead of a dropped trigger.
	b.WriteString(strings.Repeat(`)`, braces))
	b.WriteString(`$`)
	return b.String()
}

// unseen drops lessons already shown in this session and records the rest.
// Without a usable session id there is nothing to key on, so everything shows.
func unseen(hits []Lesson, stateDir, session string) []Lesson {
	session = safeID(session)
	if session == "" || stateDir == "" {
		return hits
	}
	file := filepath.Join(stateDir, session+".seen")
	seen := map[string]bool{}
	if f, err := os.Open(file); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			seen[sc.Text()] = true
		}
		f.Close()
	}

	var fresh []Lesson
	for _, l := range hits {
		if !seen[l.Name] {
			fresh = append(fresh, l)
		}
	}
	if len(fresh) == 0 {
		return nil
	}

	_, statErr := os.Stat(file)
	if os.MkdirAll(stateDir, 0o755) != nil {
		return fresh
	}
	if os.IsNotExist(statErr) {
		prune(stateDir)
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fresh
	}
	defer f.Close()
	names := make([]string, 0, len(fresh))
	for _, l := range fresh {
		names = append(names, l.Name)
	}
	sort.Strings(names)
	_, _ = f.WriteString(strings.Join(names, "\n") + "\n")
	return fresh
}

// prune removes dedupe files of sessions that ended long ago. It runs only
// when a new session file is created, so the common path never pays for it.
func prune(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-14 * 24 * time.Hour)
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".seen") {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// safeID keeps a session id usable as a file name and nothing more.
func safeID(s string) string {
	if s == "" || len(s) > 128 {
		return ""
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return ""
		}
	}
	return s
}
