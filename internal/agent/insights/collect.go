package insights

import (
	"io/fs"
	"sort"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/agent/transcript"
)

// MarkUnused records which of the installed skills no transcript invoked. A
// plugin skill is invoked as "plugin:name", so that counts as use of "name".
func (r *Report) MarkUnused(installed []string) {
	used := map[string]bool{}
	for _, c := range r.Skills {
		used[c.Name] = true
		if i := strings.LastIndex(c.Name, ":"); i >= 0 {
			used[c.Name[i+1:]] = true
		}
	}
	seen := map[string]bool{}
	r.UnusedSkills = []string{}
	for _, n := range installed {
		n = safeName(n)
		if !used[n] && !seen[n] {
			seen[n] = true
			r.UnusedSkills = append(r.UnusedSkills, n)
		}
	}
	sort.Strings(r.UnusedSkills)
}

// Collect streams the transcripts under fsys into a Report.
func Collect(fsys fs.FS, opt transcript.Options) (Report, error) {
	return CollectAll([]fs.FS{fsys}, opt)
}

// CollectAll streams the transcripts under every root into one Report.
func CollectAll(roots []fs.FS, opt transcript.Options) (Report, error) {
	r, _, err := CollectDrafts(roots, opt, DefaultThreshold)
	return r, err
}

// CollectDrafts is CollectAll that also returns the lesson drafts the
// evidence supports at th.
func CollectDrafts(roots []fs.FS, opt transcript.Options, th Threshold) (Report, []Draft, error) {
	c := NewCollector()
	var total Scan
	for _, fsys := range roots {
		st, err := transcript.Scan(fsys, opt, c.Add)
		total.Files += st.Files
		total.Lines += st.Lines
		total.Corrupt += st.Corrupt
		total.Skipped += st.Skipped
		if err != nil {
			return Report{}, nil, err
		}
	}
	r := c.Report()
	r.Scan = total
	return r, c.Drafts(th), nil
}

// maxPending bounds the tool calls waiting for their result.
const maxPending = 8192

type errKey struct{ tool, kind string }

// call is a tool call waiting for its result.
type call struct{ tool, target string }

// Collector folds events into a Report, one at a time. Its memory is bounded
// by the number of distinct names it meets, never by the size of the history.
type Collector struct {
	pending     map[string]call // tool_use id -> the call waiting for its result
	evidence    map[string]*evidence
	complaints  map[string]int
	errs        map[errKey]int
	denials     map[string]int
	skills      map[string]int
	compactions Compactions
	interrupted int
}

// NewCollector returns an empty collector.
func NewCollector() *Collector {
	return &Collector{
		pending:    map[string]call{},
		evidence:   map[string]*evidence{},
		complaints: map[string]int{},
		errs:       map[errKey]int{},
		denials:    map[string]int{},
		skills:     map[string]int{},
	}
}

// Add folds one event.
func (c *Collector) Add(e transcript.Event) {
	if e.Text != "" {
		c.prompt(e.Text)
	}
	for _, u := range e.ToolUses {
		if u.Name == "Skill" && u.Skill != "" {
			c.skills[safeName(u.Skill)]++
		}
		if len(c.pending) >= maxPending {
			clear(c.pending)
		}
		c.pending[u.ID] = call{tool: safeName(u.Name), target: u.Target}
	}
	for _, r := range e.ToolResults {
		pc, ok := c.pending[r.ID]
		tool := pc.tool
		delete(c.pending, r.ID)
		if !r.IsError {
			continue
		}
		if rule, ok := guardRule(r.Text); ok {
			c.denials["guard:"+rule]++
			continue
		}
		if !ok {
			tool = "unknown"
		}
		kind := errorType(r.Text)
		c.errs[errKey{tool, kind}]++
		c.note(e, tool, kind, pc.target)
	}
	switch e.Compaction {
	case "":
	case "auto":
		c.compactions.Auto++
	case "manual":
		c.compactions.Manual++
	default:
		c.compactions.Other++
	}
	if e.HookBlock != "" {
		c.denials["hook:"+safeName(e.HookBlock)]++
	}
}

// Report is the aggregate so far.
func (c *Collector) Report() Report {
	r := Report{
		Complaints:    counts(c.complaints),
		Denials:       counts(c.denials),
		Skills:        counts(c.skills),
		Compactions:   c.compactions,
		Interruptions: c.interrupted,
		Errors:        []ToolError{},
	}
	for k, n := range c.errs {
		r.Errors = append(r.Errors, ToolError{Tool: k.tool, Type: k.kind, Count: n})
	}
	sort.Slice(r.Errors, func(i, j int) bool {
		a, b := r.Errors[i], r.Errors[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.Tool != b.Tool {
			return a.Tool < b.Tool
		}
		return a.Type < b.Type
	})
	r.Ranking = Rank(r)
	return r
}

func counts(m map[string]int) []Count {
	out := make([]Count, 0, len(m))
	for k, n := range m {
		out = append(out, Count{k, n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// safeName keeps a tool, rule or skill name only when it looks like one, so a
// name can never carry free text into a report.
func safeName(s string) string {
	if s == "" || len(s) > 64 {
		return "other"
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.', r == ':':
		default:
			return "other"
		}
	}
	return s
}

const guardMarker = "aval guard blocked this command ("

// guardRule is the rule named by a guard denial: "(rule: reason)".
func guardRule(text string) (string, bool) {
	_, rest, ok := strings.Cut(text, guardMarker)
	if !ok {
		return "", false
	}
	end := strings.IndexAny(rest, ":)")
	if end < 0 {
		return "other", true
	}
	return safeName(rest[:end]), true
}

// errorTypes is the ordered rule table behind errorType: the first needle found
// in the lower-cased result wins.
var errorTypes = []struct{ needle, kind string }{
	{"no such tool", "unknown-tool"},
	{"string to replace not found", "edit-no-match"},
	{"file does not exist", "file-not-found"},
	{"no such file", "file-not-found"},
	{"permission denied", "permission"},
	{"doesn't want to proceed", "rejected"},
	{"was rejected", "rejected"},
	{"timed out", "timeout"},
	{"exit code", "exit-nonzero"},
	{"hook error", "hook-error"},
}

func errorType(text string) string {
	t := strings.ToLower(text)
	for _, e := range errorTypes {
		if strings.Contains(t, e.needle) {
			return e.kind
		}
	}
	return "other"
}

// complaintSignals are the Spanish phrases that mark a repeated or unwanted
// result, matched without accents and case. "para" (stop) counts only as the
// whole message: inside a sentence it is the preposition.
var complaintSignals = []struct{ name, phrase string }{
	{"otra-vez", "otra vez"},
	{"te-dije", "te dije"},
	{"no-era-eso", "no era eso"},
	{"revierte", "revierte"},
}

const interruptMarker = "[request interrupted by user"

func (c *Collector) prompt(text string) {
	t := strings.ToLower(strings.TrimSpace(text))
	switch {
	case strings.HasPrefix(t, interruptMarker):
		c.interrupted++
		return
	case strings.HasPrefix(t, "<"):
		return // injected by the harness, not typed
	}
	t = fold(t)
	for _, s := range complaintSignals {
		if strings.Contains(t, s.phrase) {
			c.complaints[s.name]++
		}
	}
	if strings.Trim(t, " .!¡?¿\n") == "para" {
		c.complaints["para"]++
	}
}

var accents = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u")

func fold(s string) string { return accents.Replace(s) }
