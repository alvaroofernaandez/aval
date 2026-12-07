package diffreview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Errors of Read.
var (
	ErrNotRepo = errors.New("diffreview: not a git repository")
	ErrNoFile  = errors.New("diffreview: no such changed file")
)

const (
	gitTimeout = 30 * time.Second
	// MaxUntracked bounds the untracked files listed.
	MaxUntracked = 500
	// MaxFileBytes is the largest untracked file shown; a larger one is
	// listed as binary, as the herdr-app mod did.
	MaxFileBytes = 1 << 20
)

// Review is the uncommitted state of a repository against HEAD.
type Review struct {
	Root   string `json:"root"`
	Branch string `json:"branch"`
	Files  []File `json:"files"`
}

// git runs git in dir without writing under .git (no index refresh or lock).
func git(dir string, stdin []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	c := exec.CommandContext(ctx, "git", append([]string{"-c", "core.quotepath=off", "--literal-pathspecs"}, args...)...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	c.Stdin = bytes.NewReader(stdin)
	return c.Output()
}

// Locate is the root and branch of the repository holding cwd ("HEAD" when
// detached).
func Locate(cwd string) (root, branch string, err error) {
	out, err := git(cwd, nil, "rev-parse", "--show-toplevel")
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return "", "", ErrNotRepo
	}
	if err != nil {
		return "", "", err
	}
	// git prints the top level with forward slashes, even on Windows.
	root = filepath.FromSlash(strings.TrimSpace(string(out)))
	branch = "HEAD"
	if b, err := git(root, nil, "symbolic-ref", "--short", "-q", "HEAD"); err == nil {
		branch = strings.TrimSpace(string(b))
	}
	return root, branch, nil
}

// Read lists the staged, unstaged and untracked files of the repository
// holding cwd, against HEAD (the empty tree before the first commit), sorted by
// path. With path empty the files carry counts and no rows; with a path, only
// that file is returned, with its rows, and ErrNoFile when it is not a change.
func Read(cwd, path string) (Review, error) {
	root, branch, err := Locate(cwd)
	if err != nil {
		return Review{}, err
	}
	base := "HEAD"
	if _, err := git(root, nil, "rev-parse", "--verify", "-q", "HEAD"); err != nil {
		tree, err := git(root, nil, "hash-object", "-t", "tree", "--stdin")
		if err != nil {
			return Review{}, fmt.Errorf("diffreview: empty tree: %w", err)
		}
		base = strings.TrimSpace(string(tree))
	}
	out, err := git(root, nil, "diff", base, "-M", "--no-ext-diff", "--no-textconv", "--no-color", "--src-prefix=a/", "--dst-prefix=b/")
	if err != nil {
		return Review{}, fmt.Errorf("diffreview: git diff: %w", err)
	}
	files := Parse(string(out))
	names, err := git(root, nil, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return Review{}, fmt.Errorf("diffreview: git ls-files: %w", err)
	}
	fresh := slices.DeleteFunc(strings.Split(string(names), "\x00"), func(s string) bool { return s == "" })
	fresh = fresh[:min(len(fresh), MaxUntracked)]
	for _, p := range fresh {
		files = append(files, File{Path: p, Status: "A", Untracked: true})
	}
	slices.SortStableFunc(files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })

	if path == "" {
		for i := range files {
			files[i].Rows = nil
		}
		return Review{Root: root, Branch: branch, Files: files}, nil
	}
	i := slices.IndexFunc(files, func(f File) bool { return f.Path == path })
	if i < 0 {
		return Review{}, ErrNoFile
	}
	f := files[i]
	if f.Untracked {
		readUntracked(root, &f)
	}
	return Review{Root: root, Branch: branch, Files: []File{f}}, nil
}

// readUntracked fills f, a path git listed as untracked, with an all-added hunk.
// A file that is not a plain file, is large or holds a NUL is shown as binary.
func readUntracked(root string, f *File) {
	p := filepath.Join(root, f.Path)
	if st, err := os.Lstat(p); err != nil || !st.Mode().IsRegular() || st.Size() > MaxFileBytes {
		f.Binary = true
		return
	}
	b, err := os.ReadFile(p)
	if err != nil || bytes.IndexByte(b, 0) >= 0 {
		f.Binary = true
		return
	}
	f.Rows = AddedFileRows(string(b))
	f.Add = max(len(f.Rows)-1, 0)
}
