package run

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/worktree"
)

// Event is what an agent reports: a state of its own, or the exit of its
// terminal.
type Event struct {
	State  string // an agent state: working, idle, blocked, done, error, clear
	Exited bool
	Code   int
}

// Worktrees makes and removes the worktree of a task.
type Worktrees interface {
	New(name string) (worktree.Task, error)
	Remove(name string) (kept bool, err error)
}

// Git is Worktrees over core/worktree, in the repo holding Dir.
type Git struct{ Dir string }

func (g Git) New(name string) (worktree.Task, error) { return worktree.New(g.Dir, name, "") }
func (g Git) Remove(name string) (bool, error)       { return worktree.Remove(g.Dir, name) }

// Agents starts and stops the agent's terminal and reports what it does.
type Agents interface {
	Start(cmd []string, cwd, workspace string) (terminal string, err error)
	Stop(terminal string) error
	// Watch calls on for each event of terminal until it exits or ctx ends.
	Watch(ctx context.Context, terminal string, on func(Event)) error
}

// Notifier tells the person something.
type Notifier interface{ Notify(text string) error }

// Runner is `aval run`.
type Runner struct {
	Store     Store
	Worktrees Worktrees
	Agents    Agents
	Notifier  Notifier
	Agent     []string // the agent's command; the prompt is appended as its last argument
	// Transcripts is where Claude Code keeps transcripts (~/.claude/projects),
	// read for the agent's test runs; empty records none.
	Transcripts string
	Now         func() time.Time
}

var slugRe = regexp.MustCompile(`[^a-z0-9._-]+`)

// runID is the plan's name and the item: odd/tasks/go-native.md#T4 is go-native-t4.
func runID(path, item string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	return strings.Trim(slugRe.ReplaceAllString(strings.ToLower(name+"-"+item), "-"), "-")
}

// Prompt is what the agent is told: the statement, where the rules are and
// when it is done.
func Prompt(file string, it Item) string {
	return fmt.Sprintf("Task %s of %s: %s\n\nFollow the rules in AGENTS.md if the repository has one. "+
		"You are done when the task is met and the tests pass. Do not tick the checkbox in the plan file "+
		"and do not commit: leave the changes in this worktree for review.", it.ID, filepath.Base(file), it.Text)
}

// Start launches the item id of the plan file path (the first open item when
// id is empty): it claims the run, makes the worktree, starts the agent in it
// and records the terminal.
func (r *Runner) Start(path, id string) (Run, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return Run{}, err
	}
	it, err := Pick(Items(string(src)), id)
	if err != nil {
		return Run{}, err
	}
	run := Run{ID: runID(path, it.ID), File: path, Item: it.ID, Title: it.Text, State: Preparing, Started: r.now().UTC()}
	if err := r.Store.Claim(run); err != nil {
		return Run{}, err
	}
	fail := func(err error) (Run, error) {
		return Run{}, errors.Join(err, r.Store.Delete(run.ID))
	}
	wt, err := r.Worktrees.New(run.ID)
	if err != nil {
		return fail(err)
	}
	cmd := append(slices.Clone(r.Agent), Prompt(path, it))
	if run.Terminal, err = r.Agents.Start(cmd, wt.Path, "task-"+run.ID); err != nil {
		return fail(err)
	}
	run.Path, run.Branch, run.State = wt.Path, wt.Branch, Running
	return run, r.Store.Save(run)
}

func (r *Runner) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now().UTC()
}

// next is the state an event moves a run to.
func next(cur State, ev Event) State {
	if ev.Exited {
		if ev.Code == 0 {
			return Done
		}
		return Blocked
	}
	switch ev.State {
	case "working", "clear":
		return Running
	case "idle", "blocked": // waiting for input or a permission
		return Waiting
	case "error":
		return Blocked
	case "done":
		return Done
	}
	return cur
}

// Track follows run id until it is done, stopped or ctx ends. Entering done or
// blocked notifies once.
func (r *Runner) Track(ctx context.Context, id string) error {
	run, err := r.Store.Load(id)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex
	var failed error
	var scan testScan // reads only what the transcripts gained since the last event
	on := func(ev Event) {
		mu.Lock()
		defer mu.Unlock()
		cur, err := r.Store.Load(id) // a stop from another process counts
		if err == nil && cur.State.Active() {
			was := cur
			cur.State = next(cur.State, ev)
			if t := r.tests(&scan, cur); t != (Tests{}) {
				cur.Tests = t
			}
			if cur != was {
				err = r.Store.Save(cur)
			}
			if cur.State != was.State {
				err = errors.Join(err, r.notify(cur))
			}
		}
		failed = errors.Join(failed, err)
		if err != nil || !cur.State.Active() {
			cancel()
		}
	}
	werr := r.Agents.Watch(ctx, run.Terminal, on)
	if ctx.Err() != nil {
		werr = nil
	}
	mu.Lock()
	defer mu.Unlock()
	return errors.Join(werr, failed)
}

// tests is the agent's last test run in its transcripts; zero when none.
func (r *Runner) tests(scan *testScan, run Run) Tests {
	if r.Transcripts == "" || run.Path == "" {
		return Tests{}
	}
	return scan.scan(TranscriptDir(r.Transcripts, run.Path), run.Started)
}

func (r *Runner) notify(run Run) error {
	if run.State != Done && run.State != Blocked {
		return nil
	}
	return r.Notifier.Notify(fmt.Sprintf("%s is %s: %s", run.ID, run.State, run.Path))
}

// Stop ends the agent of run id and marks it stopped.
func (r *Runner) Stop(id string) error {
	run, err := r.Store.Load(id)
	if err != nil || !run.State.Active() {
		return err
	}
	run.State = Stopped
	if err := r.Store.Save(run); err != nil {
		return err
	}
	return r.Agents.Stop(run.Terminal)
}

// Clean deletes the worktree and the record of every finished run whose tree
// has no changes; it returns the ids it removed and the ids it kept.
func (r *Runner) Clean() (removed, kept []string, err error) {
	runs, err := r.Store.List()
	if err != nil {
		return nil, nil, err
	}
	for _, run := range runs {
		if run.State.Active() {
			continue
		}
		switch _, err := r.Worktrees.Remove(run.ID); {
		case errors.Is(err, worktree.ErrDirty):
			kept = append(kept, run.ID)
			continue
		case err != nil && !errors.Is(err, worktree.ErrNotFound):
			return removed, kept, err
		}
		if err := r.Store.Delete(run.ID); err != nil {
			return removed, kept, err
		}
		removed = append(removed, run.ID)
	}
	return removed, kept, nil
}

// Commit is the newest commit of the run's worktree at path that no other
// local branch than branch holds: the run's own work. Empty when it has none.
func Commit(path, branch string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), commitTimeout)
	defer cancel()
	// --exclude takes a name under refs/heads, matched by the --branches after it.
	out, err := exec.CommandContext(ctx, "git", "-C", path, "rev-list", "-1", "HEAD", "--not", "--exclude="+branch, "--branches").Output()
	if err != nil {
		return "", fmt.Errorf("run: commit of %s: %w", path, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// commitTimeout bounds one look at a run's commit.
const commitTimeout = 5 * time.Second
