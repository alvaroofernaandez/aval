//go:build unix

package api

import (
	"encoding/json"
	"errors"

	"github.com/alvaroofernaandez/aval/internal/core/worktree"
)

// taskError maps a worktree failure to the protocol's error.
func taskError(err error) *Error {
	switch {
	case errors.Is(err, worktree.ErrName), errors.Is(err, worktree.ErrBase):
		return errorf(ErrBadRequest, "%v", err)
	case errors.Is(err, worktree.ErrNotFound):
		return errorf(ErrNotFound, "%v", err)
	case errors.Is(err, worktree.ErrDirty):
		return errorf(ErrDirty, "%v", err)
	}
	return errorf(ErrBadRequest, "%v", err) // not a repo, git missing: the caller's cwd
}

func taskInfo(t worktree.Task) TaskInfo {
	return TaskInfo{Name: t.Name, Path: t.Path, Branch: t.Branch, Port: t.Port, Workspace: "task-" + t.Name}
}

func (s *Server) taskNew(_ *conn, params json.RawMessage) (any, *Error) {
	var p TaskNewParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	t, err := worktree.New(p.Cwd, p.Name, p.Base)
	if err != nil {
		return nil, taskError(err)
	}
	return taskInfo(t), nil
}

func (s *Server) taskLs(_ *conn, params json.RawMessage) (any, *Error) {
	var p TaskLsParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	ts, err := worktree.List(p.Cwd)
	if err != nil {
		return nil, taskError(err)
	}
	out := []TaskInfo{}
	for _, t := range ts {
		out = append(out, taskInfo(t))
	}
	return out, nil
}

func (s *Server) taskRm(_ *conn, params json.RawMessage) (any, *Error) {
	var p TaskRmParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	kept, err := worktree.Remove(p.Cwd, p.Name)
	if err != nil {
		return nil, taskError(err)
	}
	return TaskRmResult{BranchKept: kept}, nil
}
