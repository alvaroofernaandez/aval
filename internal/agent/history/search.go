package history

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Query is a search.
type Query struct {
	Text    string
	Project string    // substring of the project directory or of the cwd
	Since   time.Time // sessions last active before this are left out
	Before  time.Time // when set, only sessions last active earlier
	Limit   int       // 0 means DefaultLimit
}

// DefaultLimit is the number of results when Query.Limit is 0.
const DefaultLimit = 10

// Result is one hit.
type Result struct {
	ID      string    `json:"id"`
	Project string    `json:"project"`
	Cwd     string    `json:"cwd"`
	Last    time.Time `json:"last"`
	Excerpt string    `json:"excerpt"`
	Resume  string    `json:"resume"`
	Score   int       `json:"score"`
}

// How well one query word matches a term, best first.
const (
	scoreExact = 5 - iota
	scorePrefix
	scoreInside
	scoreTypo
	scoreSubsequence
)

// promptBonus rewards a word found in the first prompt, the best summary of a session.
const promptBonus = 2

// Search ranks the sessions of idx against q: every word of the query must
// match, best score first, then newest. A blank text lists every session,
// newest first.
func Search(idx Index, q Query) []Result {
	words := tokens(q.Text)
	list := strings.TrimSpace(q.Text) == ""
	if len(words) == 0 && !list {
		return nil
	}
	var out []Result
	for i := range idx.Sessions {
		s := &idx.Sessions[i]
		if !passes(s, q) {
			continue
		}
		if score := sessionScore(s, words); score > 0 || list {
			out = append(out, result(s, score))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Last.After(out[j].Last)
	})
	limit := q.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func passes(s *Session, q Query) bool {
	if !q.Since.IsZero() && s.Last.Before(q.Since) {
		return false
	}
	if !q.Before.IsZero() && !s.Last.Before(q.Before) {
		return false
	}
	return q.Project == "" || strings.Contains(s.Project, q.Project) || strings.Contains(s.Cwd, q.Project)
}

// sessionScore sums the best match of every word; 0 when one word has none.
func sessionScore(s *Session, words []string) int {
	prompt := strings.ToLower(s.Prompt)
	total := 0
	for _, w := range words {
		best := bestMatch(w, s.Terms)
		if best == 0 {
			return 0
		}
		if strings.Contains(prompt, w) {
			best += promptBonus
		}
		total += best
	}
	return total
}

// bestMatch is the score of the closest term to w, 0 when none is close.
func bestMatch(w string, terms []string) int {
	best := 0
	for _, t := range terms {
		if m := matchTerm(w, t); m > best {
			if best = m; best == scoreExact {
				break
			}
		}
	}
	return best
}

func matchTerm(w, t string) int {
	switch {
	case w == t:
		return scoreExact
	case strings.HasPrefix(t, w):
		return scorePrefix
	case strings.Contains(t, w):
		return scoreInside
	case len(w) >= 3 && len(t)-len(w) <= 2 && len(w)-len(t) <= 2 && oneEdit(w, t):
		return scoreTypo
	case len(w) >= 3 && isSubsequence(w, t):
		return scoreSubsequence
	}
	return 0
}

func result(s *Session, score int) Result {
	project := s.Project
	if s.Cwd != "" {
		project = filepath.Base(s.Cwd)
	}
	return Result{ID: s.ID, Project: project, Cwd: s.Cwd, Last: s.Last, Excerpt: s.Prompt, Resume: ResumeCommand(s.Cwd, s.ID), Score: score}
}

var plainPath = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// ResumeCommand is the shell line that resumes session id from its directory.
func ResumeCommand(cwd, id string) string {
	resume := "claude --resume " + id
	if cwd == "" {
		return resume
	}
	if !plainPath.MatchString(cwd) {
		cwd = "'" + strings.ReplaceAll(cwd, "'", `'\''`) + "'"
	}
	return "cd " + cwd + " && " + resume
}
