package api

import "github.com/alvaroofernaandez/aval/internal/core/worktree"

// ErrDirty is a task.rm of a worktree with uncommitted changes.
var ErrDirty = &Error{Code: "dirty", Message: "the task's tree has uncommitted changes"}

// TaskNewParams create, or reuse, the task Name in the repo holding Cwd, on a
// branch of that name made from Base (HEAD when empty).
type TaskNewParams struct {
	Cwd  string `json:"cwd"`
	Name string `json:"name"`
	Base string `json:"base,omitempty"`
}

// TaskLsParams list the tasks of the repo holding Cwd.
type TaskLsParams struct {
	Cwd string `json:"cwd"`
}

// TaskRmParams remove the task Name of the repo holding Cwd.
type TaskRmParams struct {
	Cwd  string `json:"cwd"`
	Name string `json:"name"`
}

// TaskRmRefused is the error data of a task.rm refused with ErrHasChildren: the
// terminals that run in the worktree.
type TaskRmRefused struct {
	Terminals []string `json:"terminals"`
}

// TaskInfo is a task: its worktree, branch, port and the workspace its agents
// run in (run's workspace).
type TaskInfo struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Branch    string `json:"branch"`
	Port      int    `json:"port"`
	Workspace string `json:"workspace"`
}

// TaskRmResult says whether the branch was left in place because it is not
// merged.
type TaskRmResult struct {
	BranchKept bool `json:"branch_kept"`
}

// NewTaskInfo is the protocol's view of a worktree.
func NewTaskInfo(t worktree.Task) TaskInfo {
	return TaskInfo{Name: t.Name, Path: t.Path, Branch: t.Branch, Port: t.Port, Workspace: "task-" + t.Name}
}
