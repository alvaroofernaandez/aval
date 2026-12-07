package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeValue is built at run time so no secret-looking literal sits in the source.
func fakeValue(tag string) string { return strings.Repeat(tag, 3) + "-" + strings.ToLower(tag) + "9" }

func TestExpandFilesWritesValueToPrivateFile(t *testing.T) {
	val := fakeValue("Zq")
	s := NewMemory()
	_ = s.Set("cert", val)
	got, cleanup, err := ExpandFiles(s, []string{"tool", "--key={{secret-file:cert}}", "{{secret-file:cert}}", "plain"})
	if err != nil {
		t.Fatalf("ExpandFiles: %v", err)
	}
	defer cleanup()
	path := strings.TrimPrefix(got[1], "--key=")
	if path == got[1] || path == "" || strings.Contains(path, "{{") {
		t.Fatalf("argv[1] was not expanded to a path (%d bytes)", len(got[1]))
	}
	if got[2] != path || got[0] != "tool" || got[3] != "plain" {
		t.Errorf("the same NAME must share one file and other args stay put")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(b) != val {
		t.Errorf("file content differs from the secret value (len %d, want %d)", len(b), len(val))
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat: %v", err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("mode = %o, want 600", fi.Mode().Perm())
		}
	}
	if repo, _ := filepath.Abs("."); strings.HasPrefix(path, repo) {
		t.Errorf("the secret file lives inside the repo")
	}
	cleanup()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("file still there after cleanup: %v", err)
	}
	cleanup() // idempotent
}

func TestExpandFilesFailureLeavesNoFile(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TEMP", tmp)
	s := NewMemory()
	_ = s.Set("a", fakeValue("Kd"))
	_, cleanup, err := ExpandFiles(s, []string{"{{secret-file:a}}", "{{secret-file:nope}}"})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	cleanup()
	if es, _ := os.ReadDir(tmp); len(es) != 0 {
		t.Errorf("%d entries left in the temp dir after a failure", len(es))
	}
	if _, _, err := ExpandFiles(s, []string{"{{secret-file:-bad}}"}); !errors.Is(err, ErrInvalidName) {
		t.Errorf("bad name: err = %v, want ErrInvalidName", err)
	}
}

func TestExpandFilesLeavesSecretPlaceholderAlone(t *testing.T) {
	got, cleanup, err := ExpandFiles(NewMemory(), []string{"{{secret:x}}", "none"})
	defer cleanup()
	if err != nil || got[0] != "{{secret:x}}" {
		t.Errorf("got %d args, err %v", len(got), err)
	}
}

func TestInjectedIncludesSecretFiles(t *testing.T) {
	s := NewMemory()
	_ = s.Set("cert", fakeValue("Wx"))
	vs, err := Injected(s, nil, []string{"--k={{secret-file:cert}}"})
	if err != nil || len(vs) != 1 || vs[0].Name != "cert" {
		t.Errorf("Injected = %d values, err %v", len(vs), err)
	}
}
