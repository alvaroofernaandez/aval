package insights

import (
	"sort"
	"strings"
)

// Finding is one ranked entry: what happened, how often, an estimate of the
// turns it cost and one actionable suggestion.
type Finding struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Count      int    `json:"count"`
	TurnsLost  int    `json:"turns_lost"`
	Suggestion string `json:"suggestion"`
}

// Rank orders the report's problems by impact: frequency times the estimated
// turns one occurrence costs, ties by kind then name.
func Rank(r Report) []Finding {
	out := []Finding{}
	add := func(kind, name string, n int) {
		if n > 0 {
			out = append(out, Finding{kind, name, n, n * turnCost(kind, name), suggestion(kind, name)})
		}
	}
	for _, c := range r.Complaints {
		add("complaint", c.Name, c.Count)
	}
	for _, e := range r.Errors {
		add("error", e.Tool+":"+e.Type, e.Count)
	}
	for _, d := range r.Denials {
		add("denial", d.Name, d.Count)
	}
	add("compaction", "auto", r.Compactions.Auto)
	add("compaction", "manual", r.Compactions.Manual)
	add("interruption", "user", r.Interruptions)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.TurnsLost != b.TurnsLost {
			return a.TurnsLost > b.TurnsLost
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Name < b.Name
	})
	return out
}

// turnCost estimates the turns one occurrence loses: a complaint means the
// work is redone and re-explained, a failed edit is retried after a re-read, an
// auto compaction drops context, any other failure costs a retry.
func turnCost(kind, name string) int {
	switch kind {
	case "complaint":
		return 3
	case "error":
		if strings.HasSuffix(name, ":edit-no-match") {
			return 2
		}
		return 1
	case "denial", "interruption":
		return 2
	case "compaction":
		if name == "auto" {
			return 4
		}
		return 1
	}
	return 1
}

var complaintFixes = map[string]string{
	"otra-vez":   "The same correction comes back: write it once as a rule in CLAUDE.md or AGENTS.md.",
	"te-dije":    "An instruction was ignored: turn it into a hook or a rule the agent loads, not a one-off prompt.",
	"no-era-eso": "Requests are misread: ask for a plan first and confirm it, or add a plan gate.",
	"para":       "You stop the agent mid-run: narrow the task, or add a checkpoint before long edits.",
	"revierte":   "Changes get reverted: ask for a failing test before the change, and keep commits small.",
}

var errorFixes = map[string]string{
	"exit-nonzero":   "Commands fail: run the check the agent skips before the task (a hook or a rule naming the command).",
	"edit-no-match":  "Edits miss their target: require a Read right before an Edit, or a rule on re-reading changed files.",
	"file-not-found": "Paths are wrong: name the repository layout in a rule, or review the skill that points at them.",
	"unknown-tool":   "A tool is called that is not installed: review the MCP servers and skills that mention it.",
	"permission":     "Permission errors: review the allow list and file modes the task touches.",
	"rejected":       "You reject tool calls: tighten the rule that leads to them, or deny them in the permissions.",
	"timeout":        "Calls time out: split the command or raise its timeout in the task, not the hook.",
	"hook-error":     "A hook errors: run it by hand and fix its condition.",
}

func suggestion(kind, name string) string {
	switch kind {
	case "complaint":
		if s, ok := complaintFixes[name]; ok {
			return s
		}
	case "error":
		_, typ, _ := strings.Cut(name, ":")
		if s, ok := errorFixes[typ]; ok {
			return s
		}
		return "Review the rule or skill that leads to this failing call."
	case "denial":
		if strings.HasPrefix(name, "guard:") {
			return "Review the guard rule: if the command is legitimate, allow it with `aval guard allow --last`; if not, add a rule that stops the agent from trying."
		}
		return "Check the hook's condition: it blocks often enough that the agent should be told why before it tries."
	case "compaction":
		return "Context fills up: split the task, or use a fresh session per feature and `aval context` to watch the floor."
	case "interruption":
		return "You interrupt the agent often: give it narrower tasks or a plan to approve before it acts."
	}
	return "Review the rule or skill behind this signal."
}
