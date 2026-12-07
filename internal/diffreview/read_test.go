package diffreview

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func put(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// repoWithChanges is a repo on main with a staged edit (staged.txt), an
// unstaged one (unstaged.txt), an untracked file (new.txt) and an untracked
// binary (bin.dat).
func repoWithChanges(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, root, "init", "-q", "-b", "main")
	put(t, root, "staged.txt", "one\ntwo\n")
	put(t, root, "unstaged.txt", "a\nb\n")
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "init")
	put(t, root, "staged.txt", "one\nTWO\n")
	gitIn(t, root, "add", "staged.txt")
	put(t, root, "unstaged.txt", "a\nb\nc\n")
	put(t, root, "dir/new.txt", "x\ty\n")
	put(t, root, "bin.dat", "a\x00b")
	return root
}

func TestReadListsStagedUnstagedAndUntrackedAgainstHead(t *testing.T) {
	root := repoWithChanges(t)
	r, err := Read(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Root != root || r.Branch != "main" {
		t.Errorf("root, branch = %q, %q; want %q, main", r.Root, r.Branch, root)
	}
	type entry struct {
		Path, Status string
		Untracked    bool
		Binary       bool
		Rows         int
	}
	var got []entry
	for _, f := range r.Files {
		got = append(got, entry{f.Path, f.Status, f.Untracked, f.Binary, len(f.Rows)})
	}
	want := []entry{
		{"bin.dat", "A", true, false, 0},
		{"dir/new.txt", "A", true, false, 0},
		{"staged.txt", "M", false, false, 0},
		{"unstaged.txt", "M", false, false, 0},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("files = %+v\nwant   %+v", got, want)
	}
}

func TestReadOneFileReturnsItsRows(t *testing.T) {
	root := repoWithChanges(t)
	for _, c := range []struct {
		path    string
		add     int
		del     int
		binary  bool
		lastNew int
		text    string
	}{
		{"staged.txt", 1, 1, false, 2, "TWO"},
		{"unstaged.txt", 1, 0, false, 3, "c"},
		{"dir/new.txt", 1, 0, false, 1, "x   y"},
		{"bin.dat", 0, 0, true, 0, ""},
	} {
		r, err := Read(root, c.path)
		if err != nil || len(r.Files) != 1 {
			t.Fatalf("Read(%s) = %+v, %v", c.path, r, err)
		}
		f := r.Files[0]
		if f.Path != c.path || f.Add != c.add || f.Del != c.del || f.Binary != c.binary {
			t.Errorf("%s = %+v, want add %d del %d binary %v", c.path, f, c.add, c.del, c.binary)
		}
		if c.text != "" {
			if last := f.Rows[len(f.Rows)-1]; last.Text != c.text || last.New != c.lastNew {
				t.Errorf("%s last row = %+v, want %q at new line %d", c.path, last, c.text, c.lastNew)
			}
		}
	}
}

func TestReadRefusesAPathThatIsNotAChange(t *testing.T) {
	root := repoWithChanges(t)
	put(t, filepath.Dir(root), "secret.txt", "s")
	for _, p := range []string{"missing.txt", "../secret.txt", "/etc/passwd", ".git/config"} {
		if _, err := Read(root, p); !errors.Is(err, ErrNoFile) {
			t.Errorf("Read(%q) = %v, want ErrNoFile", p, err)
		}
	}
}

func TestReadBeforeTheFirstCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	gitIn(t, root, "init", "-q", "-b", "main")
	put(t, root, "a.txt", "a\n")
	gitIn(t, root, "add", "a.txt")
	put(t, root, "b.txt", "b\n")
	r, err := Read(root, "")
	if err != nil || len(r.Files) != 2 {
		t.Fatalf("Read = %+v, %v; want 2 files", r, err)
	}
}

func TestReadDetectsRenames(t *testing.T) {
	root := repoWithChanges(t)
	gitIn(t, root, "mv", "unstaged.txt", "moved.txt")
	r, err := Read(root, "moved.txt")
	if err != nil || len(r.Files) != 1 {
		t.Fatalf("Read = %+v, %v", r, err)
	}
	if f := r.Files[0]; f.Status != "R" || f.OldPath != "unstaged.txt" {
		t.Errorf("file = %+v, want a rename from unstaged.txt", f)
	}
}

func TestReadOutsideARepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	if _, err := Read(t.TempDir(), ""); !errors.Is(err, ErrNotRepo) {
		t.Errorf("Read outside a repo = %v, want ErrNotRepo", err)
	}
	if _, _, err := Locate(t.TempDir()); !errors.Is(err, ErrNotRepo) {
		t.Errorf("Locate outside a repo = %v, want ErrNotRepo", err)
	}
}
