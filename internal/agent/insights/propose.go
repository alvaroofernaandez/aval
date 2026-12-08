package insights

import (
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/agent/transcript"
)

// Threshold is the evidence a finding needs before it is proposed.
type Threshold struct{ Occurrences, Sessions int }

// DefaultThreshold is three occurrences across three sessions.
var DefaultThreshold = Threshold{Occurrences: 3, Sessions: 3}

// Sample is one occurrence that backs a draft.
type Sample struct {
	Session string
	Time    time.Time
	Tool    string
	Target  string // the command or file path, raw: redact before showing it
}

// Draft is a lesson as the evidence suggests it, before it is validated.
type Draft struct {
	Key         string // the finding it came from, "error:Bash:exit-nonzero"
	Name        string
	Paths       []string
	Commands    []string
	Body        string
	Occurrences int
	Sessions    int
	// Samples hold one occurrence per trigger seen; Samples[0] backs the
	// trigger the draft uses.
	Samples []Sample
}

// maxTriggers bounds the distinct triggers kept per finding.
const maxTriggers = 32

// evidence is what backs one error finding: the sessions it happened in and
// each trigger its calls could be matched by.
type evidence struct {
	tool, kind string
	occ        int
	sessions   map[string]struct{}
	triggers   map[string]*triggerEvidence
}

type triggerEvidence struct {
	n      int
	paths  []string
	cmds   []string
	sample Sample
}

var (
	wordRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	extRe  = regexp.MustCompile(`^\.[A-Za-z0-9]+$`)
)

// derive is the trigger a failed call suggests: its command's first word for
// Bash, the extension of the file for the tools the lessons hook watches.
func derive(tool, target string) (paths, cmds []string, ok bool) {
	if tool == "Bash" {
		f := strings.Fields(target)
		if len(f) == 0 || !wordRe.MatchString(f[0]) {
			return nil, nil, false
		}
		return nil, []string{"^" + regexp.QuoteMeta(f[0]) + `\b`}, true
	}
	switch tool {
	case "Edit", "Write", "MultiEdit", "NotebookEdit":
		if ext := filepath.Ext(target); extRe.MatchString(ext) {
			return []string{"**/*" + ext}, nil, true
		}
	}
	return nil, nil, false
}

// note records one failed call as evidence for the finding "error:tool:kind".
func (c *Collector) note(e transcript.Event, tool, kind, target string) {
	paths, cmds, ok := derive(tool, target)
	if !ok {
		return
	}
	key := "error:" + tool + ":" + kind
	ev := c.evidence[key]
	if ev == nil {
		ev = &evidence{tool: tool, kind: kind, sessions: map[string]struct{}{}, triggers: map[string]*triggerEvidence{}}
		c.evidence[key] = ev
	}
	ev.occ++
	ev.sessions[e.Session] = struct{}{}
	id := strings.Join(append(paths, cmds...), "")
	t := ev.triggers[id]
	if t == nil && len(ev.triggers) < maxTriggers {
		t = &triggerEvidence{paths: paths, cmds: cmds, sample: Sample{Session: e.Session, Time: e.Time, Tool: tool, Target: target}}
		ev.triggers[id] = t
	}
	if t != nil {
		t.n++
	}
}

// Drafts returns the drafts the collected evidence supports: one per error
// finding that reaches th and has a trigger, ordered by finding key.
func (c *Collector) Drafts(th Threshold) []Draft {
	keys := make([]string, 0, len(c.evidence))
	for k := range c.evidence {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []Draft
	for _, k := range keys {
		if ev := c.evidence[k]; ev.occ >= th.Occurrences && len(ev.sessions) >= th.Sessions {
			out = append(out, ev.draft(k))
		}
	}
	return out
}

func (ev *evidence) draft(key string) Draft {
	ids := make([]string, 0, len(ev.triggers))
	for id := range ev.triggers {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := ev.triggers[ids[i]], ev.triggers[ids[j]]
		if a.n != b.n {
			return a.n > b.n
		}
		return ids[i] < ids[j]
	})
	top := ev.triggers[ids[0]]
	d := Draft{
		Key: key, Name: draftName(ev.tool, ev.kind), Paths: top.paths, Commands: top.cmds,
		Occurrences: ev.occ, Sessions: len(ev.sessions),
	}
	d.Body = suggestion("error", ev.tool+":"+ev.kind) + " Seen " + strconv.Itoa(ev.occ) + " times in " + strconv.Itoa(len(ev.sessions)) + " sessions."
	for _, id := range ids {
		d.Samples = append(d.Samples, ev.triggers[id].sample)
	}
	return d
}

var nameRe = regexp.MustCompile(`[^a-z0-9]+`)

// draftName is a valid lesson name for the finding.
func draftName(tool, kind string) string {
	return "insights-" + strings.Trim(nameRe.ReplaceAllString(strings.ToLower(tool+"-"+kind), "-"), "-")
}
