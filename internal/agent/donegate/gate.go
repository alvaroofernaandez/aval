package donegate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ErrNotInstalled is what a Runner returns when the tool is not on the machine.
var ErrNotInstalled = errors.New("donegate: tool not installed")

// Git is the part of git the gate needs.
type Git interface {
	Head(dir string) (string, error)
	// Dirty maps every modified or untracked path to a hash of its content.
	Dirty(dir string) (map[string]string, error)
	// Since lists the files that changed between rev and HEAD.
	Since(dir, rev string) ([]string, error)
}

// Result is one finished check.
type Result struct {
	Output string
	OK     bool
}

// Runner runs a check; ctx carries what is left of the budget.
type Runner interface {
	Run(ctx context.Context, dir string, argv []string) (Result, error)
}

// Options is everything the gate touches, so tests inject all of it.
type Options struct {
	Dir      string
	Cache    string
	Budget   time.Duration
	MaxLines int
	Now      func() time.Time
	Git      Git
	Runner   Runner
	Repo     Repo
}

type stopInput struct {
	SessionID      string `json:"session_id"`
	Cwd            string `json:"cwd"`
	StopHookActive bool   `json:"stop_hook_active"`
}

// mark is the turn-start state.
type mark struct {
	Head  string            `json:"head"`
	Dirty map[string]string `json:"dirty"`
}

var unsafeID = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

func markPath(opt Options, session string) string {
	return filepath.Join(opt.Cache, "done-gate", "mark."+unsafeID.ReplaceAllString(session, "_")+".json")
}

// DefaultBudget and DefaultMaxLines are what a zero Options means.
const (
	DefaultBudget   = 90 * time.Second
	DefaultMaxLines = 40
)

// withDefaults fills what the caller left empty: the real git, runner, clock
// and working tree, rooted at cwd when Dir is empty.
func (o Options) withDefaults(cwd string) Options {
	if o.Dir == "" {
		o.Dir = cwd
	}
	if o.Dir == "" {
		o.Dir, _ = os.Getwd()
	}
	if o.Repo == nil {
		o.Repo = SystemRepo{Dir: o.Dir}
	}
	if o.Git == nil {
		o.Git = SystemGit{}
	}
	if o.Runner == nil {
		o.Runner = ExecRunner{}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Budget <= 0 {
		o.Budget = DefaultBudget
	}
	if o.MaxLines <= 0 {
		o.MaxLines = DefaultMaxLines
	}
	return o
}

// Mark saves the state at the start of the turn (UserPromptSubmit). It never
// fails the prompt: a mark that could not be saved only widens the next check.
func Mark(in io.Reader, opt Options) {
	var p stopInput
	_ = json.NewDecoder(in).Decode(&p)
	opt = opt.withDefaults(p.Cwd)
	head, err := opt.Git.Head(opt.Dir)
	dirty, err2 := opt.Git.Dirty(opt.Dir)
	if err != nil || err2 != nil {
		return
	}
	b, _ := json.Marshal(mark{Head: head, Dirty: dirty})
	path := markPath(opt, p.SessionID)
	if os.MkdirAll(filepath.Dir(path), 0o755) == nil {
		_ = os.WriteFile(path, b, 0o644)
	}
}

// changedCode is the code files that changed in this turn.
func changedCode(opt Options, session string) ([]string, error) {
	dirty, err := opt.Git.Dirty(opt.Dir)
	if err != nil {
		return nil, err
	}
	var m mark
	haveMark := false
	if b, err := os.ReadFile(markPath(opt, session)); err == nil && json.Unmarshal(b, &m) == nil {
		haveMark = true
	}
	set := map[string]bool{}
	for p, h := range dirty {
		if !haveMark || m.Dirty[p] != h {
			set[p] = true
		}
	}
	if haveMark {
		if head, err := opt.Git.Head(opt.Dir); err == nil && head != m.Head {
			since, err := opt.Git.Since(opt.Dir, m.Head)
			if err != nil {
				return nil, err
			}
			for _, p := range since {
				set[p] = true
			}
		}
	}
	var out []string
	for p := range set {
		if IsCode(p) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

type failure struct {
	cmd    Command
	output string
}

// Run is the Stop hook: it blocks at most once, and only on a real failure.
// Anything it cannot determine (no git, no tool, no time) lets the stop go.
func Run(in io.Reader, out io.Writer, opt Options) {
	var p stopInput
	_ = json.NewDecoder(in).Decode(&p)
	if p.StopHookActive {
		return
	}
	opt = opt.withDefaults(p.Cwd)
	changed, err := changedCode(opt, p.SessionID)
	if err != nil || len(changed) == 0 {
		return
	}
	cmds := Plan(changed, opt.Repo)
	if len(cmds) == 0 {
		return
	}
	start := opt.Now()
	var fails []failure
	partial := false
	for _, c := range cmds {
		left := opt.Budget - opt.Now().Sub(start)
		if left <= 0 {
			partial = true
			break
		}
		ctx, cancel := context.WithTimeout(context.Background(), left)
		res, err := opt.Runner.Run(ctx, opt.Dir, c.Argv)
		cancel()
		switch {
		case errors.Is(err, ErrNotInstalled):
			continue
		case err != nil: // timed out, or could not run: not a verdict
			partial = true
		case !res.OK:
			fails = append(fails, failure{c, res.Output})
		}
		if partial {
			break
		}
	}
	switch {
	case len(fails) > 0:
		reason := blockReason(fails, opt.MaxLines)
		if partial {
			reason += "\n(the check ran out of time; later checks did not run)"
		}
		_ = json.NewEncoder(out).Encode(map[string]string{"decision": "block", "reason": reason})
	case partial:
		_ = json.NewEncoder(out).Encode(map[string]string{
			"systemMessage": "done-gate: the check was partial (" + opt.Budget.String() + " budget); not blocking. Run the tests yourself.",
		})
	}
}

var important = regexp.MustCompile(`(?i)(--- FAIL|^FAIL|panic:|\berror\b|\bfailed\b|✗|×|assert|expected|received|\.go:\d+|\.tsx?:\d+)`)

// blockReason is the failing lines of every failed check, cut to max lines.
func blockReason(fails []failure, max int) string {
	if max <= 0 {
		max = 40
	}
	var lines []string
	for _, f := range fails {
		lines = append(lines, fmt.Sprintf("done-gate: `%s` failed. Fix it before you finish:", strings.Join(f.cmd.Argv, " ")))
		lines = append(lines, excerpt(f.output)...)
	}
	if len(lines) > max {
		lines = append(lines[:max], fmt.Sprintf("... %d more lines", len(lines)-max))
	}
	return strings.Join(lines, "\n")
}

// excerpt keeps the lines that say what failed, or the tail when none do.
func excerpt(output string) []string {
	var all, hit []string
	for _, l := range strings.Split(strings.TrimRight(output, "\n"), "\n") {
		all = append(all, l)
		if important.MatchString(l) {
			hit = append(hit, l)
		}
	}
	if len(hit) > 0 {
		return hit
	}
	if len(all) > 10 {
		all = all[len(all)-10:]
	}
	return all
}
