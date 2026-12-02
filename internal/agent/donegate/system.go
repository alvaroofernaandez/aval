package donegate

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// SystemRepo reads the real working tree under Dir.
type SystemRepo struct{ Dir string }

// Exists reports whether rel exists under Dir.
func (r SystemRepo) Exists(rel string) bool {
	_, err := os.Stat(filepath.Join(r.Dir, filepath.FromSlash(rel)))
	return err == nil
}

// Read returns the content of rel under Dir.
func (r SystemRepo) Read(rel string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(r.Dir, filepath.FromSlash(rel)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	return b, err
}

// SystemGit is Git over the git binary.
type SystemGit struct{}

func git(dir string, args ...string) ([]byte, error) {
	if !inRepo(dir) {
		return nil, ErrNotRepo
	}
	c := exec.Command("git", append([]string{"-c", "core.quotepath=off"}, args...)...)
	c.Dir = dir
	return c.Output()
}

// Head is the current commit.
func (SystemGit) Head(dir string) (string, error) {
	b, err := git(dir, "rev-parse", "HEAD")
	return strings.TrimSpace(string(b)), err
}

// Dirty maps every modified, added or untracked file to a hash of its content.
func (SystemGit) Dirty(dir string) (map[string]string, error) {
	b, err := git(dir, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	parts := strings.Split(string(b), "\x00")
	for i := 0; i < len(parts); i++ {
		e := parts[i]
		if len(e) < 4 {
			continue
		}
		status, p := e[:2], e[3:]
		if strings.ContainsAny(status, "RC") {
			i++ // the next entry is the original path
		}
		content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil {
			continue // deleted
		}
		sum := sha1.Sum(content)
		out[p] = hex.EncodeToString(sum[:])
	}
	return out, nil
}

// Since lists the files that changed between rev and HEAD.
func (SystemGit) Since(dir, rev string) ([]string, error) {
	b, err := git(dir, "diff", "--name-only", "-z", "--diff-filter=d", rev, "HEAD")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range strings.Split(string(b), "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

// ExecRunner runs a check as a child process.
type ExecRunner struct{}

// Run runs argv in dir. A failing exit status is a failed Result; only a
// missing tool or an expired context is an error.
func (ExecRunner) Run(ctx context.Context, dir string, argv []string) (Result, error) {
	c := exec.CommandContext(ctx, argv[0], argv[1:]...)
	c.Dir = dir
	c.WaitDelay = 2 * time.Second
	var buf bytes.Buffer
	c.Stdout, c.Stderr = &buf, &buf
	err := c.Run()
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
		return Result{Output: buf.String(), OK: true}, nil
	case errors.As(err, &exit):
		return Result{Output: buf.String()}, nil
	case errors.Is(err, exec.ErrNotFound):
		return Result{}, ErrNotInstalled
	}
	return Result{}, err
}

// ErrNotRepo is returned without starting git when dir is in no repository.
var ErrNotRepo = errors.New("donegate: not in a git repository")

// inRepo reports a .git (a folder, or a worktree's file) in dir or above it.
func inRepo(dir string) bool {
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return true
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
}
