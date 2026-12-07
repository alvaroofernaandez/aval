// Package worktree is the per-task worktree of aval core, ported from the zsh
// helper wt: .worktrees/<name> on its own branch, the repo's ignored .env files
// and a port no other worktree of the repo uses.
package worktree

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	ErrName     = errors.New("worktree: invalid task name")
	ErrBase     = errors.New("worktree: no such base")
	ErrNotFound = errors.New("worktree: no such task")
	ErrDirty    = errors.New("worktree: the tree has uncommitted changes")
)

// The range wt has always used; never the default 3000.
const (
	portMin   = 3100
	portCount = 500
)

// Task is a worktree of the repo under .worktrees. Port is 0 when its
// .env.local sets none.
type Task struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
	Port   int    `json:"port"`
}

var (
	nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	portRe = regexp.MustCompile(`(?m)^PORT=(\d+)$`)
)

// git runs git in dir and returns its trimmed stdout.
func git(dir string, args ...string) (string, error) {
	var out, stderr bytes.Buffer
	c := exec.Command("git", args...)
	c.Dir, c.Stdout, c.Stderr = dir, &out, &stderr
	if err := c.Run(); err != nil {
		return "", fmt.Errorf("worktree: git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// root is the main checkout of the repo holding dir, also from inside one of
// its worktrees.
func root(dir string) (string, error) {
	common, err := git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	common = filepath.FromSlash(common) // git prints forward slashes on Windows
	if filepath.Base(common) == ".git" {
		return filepath.Dir(common), nil
	}
	top, err := git(dir, "rev-parse", "--show-toplevel")
	return filepath.FromSlash(top), err
}

func validName(n string) bool {
	return nameRe.MatchString(n) && !strings.Contains(n, "..") && !strings.HasSuffix(n, ".lock") && !strings.HasSuffix(n, ".")
}

// New creates .worktrees/<name> in the repo holding dir on branch <name>
// (from base, HEAD when empty; an existing branch is reused), copies the
// ignored .env files and gives it a port. A worktree that exists is reused
// and keeps the PORT it has.
func New(dir, name, base string) (Task, error) {
	if !validName(name) {
		return Task{}, fmt.Errorf("%w: %q", ErrName, name)
	}
	r, err := root(dir)
	if err != nil {
		return Task{}, err
	}
	path := filepath.Join(r, ".worktrees", name)
	if _, err := os.Stat(path); err != nil {
		if err := create(r, path, name, base); err != nil {
			return Task{}, err
		}
	}
	t := Task{Name: name, Path: path, Branch: name}
	if t.Port = portOf(path); t.Port == 0 {
		if t.Port, err = pickPort(r, name); err != nil {
			return Task{}, err
		}
		if err := appendFile(filepath.Join(path, ".env.local"), fmt.Sprintf("PORT=%d\n", t.Port)); err != nil {
			return Task{}, err
		}
	}
	return t, nil
}

func create(r, path, name, base string) error {
	if _, err := git(r, "show-ref", "--verify", "--quiet", "refs/heads/"+name); err == nil {
		if _, err := git(r, "worktree", "add", "-q", path, name); err != nil {
			return err
		}
	} else {
		if base == "" {
			base = "HEAD"
		}
		if _, err := git(r, "rev-parse", "--verify", "--quiet", base+"^{commit}"); err != nil {
			return fmt.Errorf("%w: %q", ErrBase, base)
		}
		if _, err := git(r, "worktree", "add", "-q", "-b", name, path, base); err != nil {
			return err
		}
	}
	return copyEnv(r, path)
}

// copyEnv copies the repo's ignored .env* files, except .env.example, into path.
func copyEnv(r, path string) error {
	files, err := filepath.Glob(filepath.Join(r, ".env*"))
	if err != nil {
		return err
	}
	for _, f := range files {
		if fi, err := os.Stat(f); err != nil || !fi.Mode().IsRegular() || filepath.Base(f) == ".env.example" {
			continue
		}
		if _, err := git(r, "check-ignore", "-q", f); err != nil {
			continue // tracked or not ignored: the worktree already has it, or must not
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(path, filepath.Base(f)), b, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func appendFile(path, s string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(s); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// portOf is the PORT in path's .env.local, 0 when there is none.
func portOf(path string) int {
	b, err := os.ReadFile(filepath.Join(path, ".env.local"))
	if err != nil {
		return 0
	}
	m := portRe.FindSubmatch(b)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(string(m[1]))
	return n
}

// pickPort is the name's own port in the range, or the next one no other
// worktree of the repo uses. The result is stored in the worktree, which is
// what keeps it stable.
func pickPort(r, name string) (int, error) {
	tasks, err := List(r)
	if err != nil {
		return 0, err
	}
	used := map[int]bool{}
	for _, t := range tasks {
		used[t.Port] = true
	}
	start := int(crc32.ChecksumIEEE([]byte(name)) % portCount)
	for i := range portCount {
		if p := portMin + (start+i)%portCount; !used[p] {
			return p, nil
		}
	}
	return 0, fmt.Errorf("worktree: all %d ports of %d-%d are taken", portCount, portMin, portMin+portCount-1)
}

// List returns the worktrees under .worktrees of the repo holding dir.
func List(dir string) ([]Task, error) {
	r, err := root(dir)
	if err != nil {
		return nil, err
	}
	out, err := git(r, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	prefix := filepath.Join(r, ".worktrees") + string(filepath.Separator)
	var tasks []Task
	for _, block := range strings.Split(out, "\n\n") {
		var t Task
		for _, line := range strings.Split(block, "\n") {
			switch k, v, _ := strings.Cut(line, " "); k {
			case "worktree":
				t.Path = filepath.FromSlash(v)
			case "branch":
				t.Branch = strings.TrimPrefix(v, "refs/heads/")
			}
		}
		if strings.HasPrefix(t.Path, prefix) {
			t.Name = strings.TrimPrefix(t.Path, prefix)
			t.Port = portOf(t.Path)
			tasks = append(tasks, t)
		}
	}
	return tasks, nil
}

// Remove deletes the task's worktree, refusing a tree with changes, and its
// branch when git accepts it as merged; kept reports a branch left in place.
func Remove(dir, name string) (kept bool, err error) {
	if !validName(name) {
		return false, fmt.Errorf("%w: %q", ErrName, name)
	}
	r, err := root(dir)
	if err != nil {
		return false, err
	}
	path := filepath.Join(r, ".worktrees", name)
	if _, err := os.Stat(path); err != nil {
		return false, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	if st, err := git(path, "status", "--porcelain"); err != nil {
		return false, err
	} else if st != "" {
		return false, fmt.Errorf("%w: %s", ErrDirty, name)
	}
	branch, err := git(path, "branch", "--show-current")
	if err != nil {
		return false, err
	}
	if _, err := git(r, "worktree", "remove", path); err != nil {
		return false, err
	}
	if branch == "" {
		return false, nil
	}
	_, err = git(r, "branch", "-d", branch)
	return err != nil, nil
}
