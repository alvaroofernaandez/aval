// Package diffreview reads the uncommitted diff of a repository, parses it into
// rows numbered on both sides, keeps per-line review comments and composes the
// one message that carries them to an agent. It is a leaf: it imports nothing
// internal. The parsing and message logic port
// config/herdr-app/mods/diff-review/logic.js.
package diffreview

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Row is one line of a file's diff. Kind is "@" (hunk header), "+", "-", " "
// (context) or "\\" (no newline marker). Old and New are 1-based line numbers,
// 0 where the row has none.
type Row struct {
	Kind string `json:"kind"`
	Old  int    `json:"old,omitempty"`
	New  int    `json:"new,omitempty"`
	Text string `json:"text"`
}

// File is one changed file. Status is "M", "A", "D" or "R".
type File struct {
	Path      string `json:"path"`
	OldPath   string `json:"old_path,omitempty"`
	Status    string `json:"status"`
	Binary    bool   `json:"binary,omitempty"`
	Untracked bool   `json:"untracked,omitempty"`
	Add       int    `json:"add"`
	Del       int    `json:"del"`
	Rows      []Row  `json:"rows,omitempty"`
}

// Comment is a review comment on one line. Side is "old" for a removed line,
// "new" for any other; Code is the text of the line.
type Comment struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Path string `json:"path"`
	Side string `json:"side"`
	Line int    `json:"line"`
	Code string `json:"code"`
	Text string `json:"text"`
}

// Agent is a terminal the comments can go to. Status is the agent state.
type Agent struct {
	Address string
	Space   string
	Tab     string
	Status  string
}

// The reasons comments cannot go to an agent now.
var (
	ErrNoAgent      = errors.New("diffreview: no agent in this space")
	ErrAgentWorking = errors.New("diffreview: the agent is working")
	ErrAgentBlocked = errors.New("diffreview: the agent is waiting on a prompt")
)

var (
	diffHeader = regexp.MustCompile(`^diff --git a/(.*) b/(.*)$`)
	hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@`)
)

// untab pads each tab to the next 4-column stop: text draws a tab as nothing.
func untab(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	var b strings.Builder
	for _, seg := range strings.SplitAfter(s, "\t") {
		if !strings.HasSuffix(seg, "\t") {
			b.WriteString(seg)
			break
		}
		seg = strings.TrimSuffix(seg, "\t")
		b.WriteString(seg)
		b.WriteString(strings.Repeat(" ", 4-utf8.RuneCountInString(seg)%4))
	}
	return b.String()
}

func stripPrefix(p string) string {
	if len(p) > 1 && (p[0] == 'a' || p[0] == 'b') && p[1] == '/' {
		return p[2:]
	}
	return p
}

// Parse reads unified diff output (as `git diff` prints it) into files, rows
// numbered on both sides.
func Parse(text string) []File {
	var files []File
	var file *File
	var old, next int
	inHunk := false
	for line := range strings.SplitSeq(text, "\n") {
		if rest, ok := strings.CutPrefix(line, "diff --git "); ok {
			f := File{Path: rest, Status: "M"}
			if m := diffHeader.FindStringSubmatch(line); m != nil {
				f.OldPath, f.Path = m[1], m[2]
			}
			files = append(files, f)
			file, inHunk = &files[len(files)-1], false
			continue
		}
		if file == nil {
			continue
		}
		if m := hunkHeader.FindStringSubmatch(line); m != nil {
			old, _ = strconv.Atoi(m[1])
			next, _ = strconv.Atoi(m[2])
			inHunk = true
			file.Rows = append(file.Rows, Row{Kind: "@", Text: line})
			continue
		}
		if !inHunk {
			file.header(line)
		} else if line != "" {
			file.row(line, &old, &next)
		}
	}
	return files
}

// header applies one line between a file's "diff --git" line and its first hunk.
func (f *File) header(line string) {
	switch {
	case strings.HasPrefix(line, "new file mode"):
		f.Status = "A"
	case strings.HasPrefix(line, "deleted file mode"):
		f.Status = "D"
	case strings.HasPrefix(line, "rename from "):
		f.OldPath, f.Status = line[len("rename from "):], "R"
	case strings.HasPrefix(line, "rename to "):
		f.Path = line[len("rename to "):]
	case strings.HasPrefix(line, "Binary files "), line == "GIT binary patch":
		f.Binary = true
	case strings.HasPrefix(line, "+++ ") && line != "+++ /dev/null":
		f.Path = stripPrefix(line[4:])
	}
}

// row adds one line of a hunk, numbered from *old and *next, and advances them.
func (f *File) row(line string, old, next *int) {
	body := untab(line[1:])
	switch line[0] {
	case '+':
		f.Rows = append(f.Rows, Row{Kind: "+", New: *next, Text: body})
		f.Add++
		*next++
	case '-':
		f.Rows = append(f.Rows, Row{Kind: "-", Old: *old, Text: body})
		f.Del++
		*old++
	case ' ':
		f.Rows = append(f.Rows, Row{Kind: " ", Old: *old, New: *next, Text: body})
		*old++
		*next++
	case '\\':
		f.Rows = append(f.Rows, Row{Kind: "\\", Text: line})
	}
}

// AddedFileRows shows an untracked file as one all-added hunk.
func AddedFileRows(text string) []Row {
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	rows := []Row{{Kind: "@", Text: fmt.Sprintf("@@ -0,0 +1,%d @@", len(lines))}}
	for i, l := range lines {
		rows = append(rows, Row{Kind: "+", New: i + 1, Text: untab(l)})
	}
	return rows
}

// KeyOf identifies the line of path on side ("old" or "new") by its number.
func KeyOf(path, side string, line int) string {
	return fmt.Sprintf("%s:%s:%d", path, side, line)
}

// CommentKey identifies a line: removed lines by their old number, the rest by
// their new one. Hunk headers and markers have none (ok is false).
func CommentKey(path string, r Row) (key string, ok bool) {
	switch r.Kind {
	case "-":
		return KeyOf(path, "old", r.Old), true
	case "+", " ":
		return KeyOf(path, "new", r.New), true
	}
	return "", false
}

// Message is what FormatMessage composes comments into; Source names the
// program the comments come from.
type Message struct {
	Repo, Branch, Source string
	Comments             []Comment
}

// FormatMessage is the one message pasted into the agent: comments in file and
// line order, each with the code it is about.
func FormatMessage(m Message) string {
	sorted := slices.Clone(m.Comments)
	slices.SortStableFunc(sorted, func(a, b Comment) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	out := []string{fmt.Sprintf("Review comments on %s@%s (from %s):", m.Repo, m.Branch, m.Source), ""}
	for i, c := range sorted {
		where := fmt.Sprintf("%s:%d", c.Path, c.Line)
		if c.Side == "old" {
			where += " (removed line)"
		}
		text := strings.ReplaceAll(strings.TrimSpace(c.Text), "\n", "\n   ")
		out = append(out, fmt.Sprintf("%d. %s — %s\n   > %s", i+1, where, text, strings.TrimSpace(c.Code)))
	}
	return strings.Join(out, "\n")
}

var statusRank = map[string]int{"idle": 0, "done": 0, "blocked": 1, "working": 2}

func rank(status string) int {
	if r, ok := statusRank[status]; ok {
		return r
	}
	return 3
}

// PickTargets are the agents comments can go to: those in tab of space, else
// those in space, ready ones first. Preferred keeps chosen when it is still
// present.
func PickTargets(agents []Agent, space, tab, chosen string) (candidates []Agent, preferred string) {
	var inSpace, inTab []Agent
	for _, a := range agents {
		if a.Space != space {
			continue
		}
		inSpace = append(inSpace, a)
		if a.Tab == tab {
			inTab = append(inTab, a)
		}
	}
	candidates = inSpace
	if len(inTab) > 0 {
		candidates = inTab
	}
	slices.SortStableFunc(candidates, func(a, b Agent) int { return rank(a.Status) - rank(b.Status) })
	if len(candidates) == 0 {
		return []Agent{}, ""
	}
	if slices.ContainsFunc(candidates, func(a Agent) bool { return a.Address == chosen }) {
		return candidates, chosen
	}
	return candidates, candidates[0].Address
}

// SendBlocker is why comments cannot go to a now, or nil. The errors match
// ErrNoAgent, ErrAgentWorking and ErrAgentBlocked.
func SendBlocker(a *Agent) error {
	switch {
	case a == nil:
		return ErrNoAgent
	case a.Status == "working":
		return fmt.Errorf("%w: %s; send when it stops", ErrAgentWorking, a.Address)
	case a.Status == "blocked":
		return fmt.Errorf("%w: %s; answer it first", ErrAgentBlocked, a.Address)
	}
	return nil
}

// StoreKey is the key of one repository and branch on one machine.
func StoreKey(machine, root, branch string) string {
	return "diff-review:" + machine + ":" + root + "@" + branch
}
