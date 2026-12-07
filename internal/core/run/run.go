package run

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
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
	Now       func() time.Time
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
	run := Run{ID: runID(path, it.ID), File: path, Item: it.ID, State: Preparing, Started: r.now().UTC()}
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
