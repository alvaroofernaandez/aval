// Package notes is the per-repo notes file `.aval/notes.md`: a few dated
// facts (decision, gotcha, next) the agent sees at SessionStart. It prunes
// itself on every write, so it stays small and never outlives its evidence.
package notes

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	MaxEntries = 25
	MaxBytes   = 2048
	MaxAge     = 60 * 24 * time.Hour
)

var (
	ErrKind  = errors.New("notes: kind must be decision, gotcha or next")
	ErrEmpty = errors.New("notes: text must be one non-empty line")
)

// kinds in the order Render shows them.
var kinds = []string{"next", "gotcha", "decision"}

const dateLayout = "2006-01-02"

var line = regexp.MustCompile(`^- \[(\d{4}-\d{2}-\d{2})\] (next|gotcha|decision): (.+?)(?: \(evidence: (.+)\))?$`)

// Note is one line of the file.
type Note struct {
	Date                 time.Time
	Kind, Text, Evidence string
}

// New validates a note before it is added.
func New(date time.Time, kind, text, evidence string) (Note, error) {
	text, evidence = strings.TrimSpace(text), strings.TrimSpace(evidence)
	if !slices.Contains(kinds, kind) {
		return Note{}, ErrKind
	}
	if text == "" || strings.ContainsAny(text+evidence, "\r\n") {
		return Note{}, ErrEmpty
	}
	return Note{Date: date.UTC().Truncate(24 * time.Hour), Kind: kind, Text: text, Evidence: evidence}, nil
}

// Parse reads the notes in b, oldest first; other lines are ignored.
func Parse(b []byte) []Note {
	var ns []Note
	for l := range strings.SplitSeq(string(b), "\n") {
		m := line.FindStringSubmatch(strings.TrimRight(l, "\r"))
		if m == nil {
			continue
		}
		d, err := time.Parse(dateLayout, m[1])
		if err != nil {
			continue
		}
		ns = append(ns, Note{Date: d, Kind: m[2], Text: m[3], Evidence: m[4]})
	}
	return ns
}

// Format writes the notes as the file holds them.
func Format(ns []Note) []byte {
	var b strings.Builder
	for _, n := range ns {
		b.WriteString(n.line())
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

func (n Note) line() string {
	s := "- [" + n.Date.Format(dateLayout) + "] " + n.Kind + ": " + n.Text
	if n.Evidence != "" {
		s += " (evidence: " + n.Evidence + ")"
	}
	return s
}

// Prune drops notes older than MaxAge and notes whose evidence path no longer
// exists, then the oldest until MaxEntries and MaxBytes hold.
func Prune(ns []Note, now time.Time, exists func(path string) bool) []Note {
	var kept []Note
	for _, n := range ns {
		if now.Sub(n.Date) > MaxAge || (n.Evidence != "" && !exists(n.Evidence)) {
			continue
		}
		kept = append(kept, n)
	}
	for len(kept) > MaxEntries || (len(kept) > 0 && len(Format(kept)) > MaxBytes) {
		kept = kept[1:]
	}
	return kept
}

// Render is the notes for the session context, next first, or "" for none.
func Render(ns []Note) string {
	var b strings.Builder
	for _, k := range kinds {
		for i := len(ns) - 1; i >= 0; i-- {
			if ns[i].Kind == k {
				b.WriteString(ns[i].line()[2:] + "\n")
			}
		}
	}
	return b.String()
}
