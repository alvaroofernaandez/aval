package api

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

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

func (s *Server) taskNew(_ *conn, params json.RawMessage) (any, *Error) {
	var p TaskNewParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	t, err := worktree.New(p.Cwd, p.Name, p.Base)
	if err != nil {
		return nil, taskError(err)
	}
	return NewTaskInfo(t), nil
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
		out = append(out, NewTaskInfo(t))
	}
	return out, nil
}

func (s *Server) taskRm(_ *conn, params json.RawMessage) (any, *Error) {
	var p TaskRmParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	ts, err := worktree.List(p.Cwd)
	if err != nil {
		return nil, taskError(err)
	}
	for _, t := range ts {
		if t.Name != p.Name {
			continue
		}
		if ids := s.runningIn(t.Path); len(ids) > 0 {
			e := errorf(ErrHasChildren, "%s has running terminals: %s", p.Name, strings.Join(ids, " "))
			e.Data, _ = json.Marshal(TaskRmRefused{Terminals: ids})
			return nil, e
		}
	}
	kept, err := worktree.Remove(p.Cwd, p.Name)
	if err != nil {
		return nil, taskError(err)
	}
	return TaskRmResult{BranchKept: kept}, nil
}

// runningIn lists the running terminals that started in dir or below it.
func (s *Server) runningIn(dir string) []string {
	s.mu.Lock()
	running := slices.DeleteFunc(s.terminals(), func(x placed) bool { return s.live[x.ID] == nil })
	s.mu.Unlock()
	dir = realPath(dir) // the disk is read without the lock
	var ids []string
	for _, x := range running {
		rel, err := filepath.Rel(dir, realPath(x.Cwd))
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			ids = append(ids, string(x.ID))
		}
	}
	return ids
}

// realPath is p with its symlinks resolved, p itself when it cannot be.
func realPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return p
}
