package main

import (
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

var errSpawnBoom = errors.New("spawn failed")

// fileRun runs `exec -- <this binary> {{secret-file:KEY}}` with both streams on
// a terminal, where a plain exec would replace the process. It returns what the
// child saw while it ran and the error of the command.
func fileRun(t *testing.T, value string, spawnErr error) (path, content string, mode os.FileMode, execCalled bool, err error) {
	t.Helper()
	st := secrets.NewMemory()
	if e := st.Set("KEY", value); e != nil {
		t.Fatal(e)
	}
	d := secretsDeps{
		store: st, dir: t.TempDir(), tty: func(io.Writer) bool { return true },
		exec: func(string, []string, []string) error { execCalled = true; return nil },
		spawn: func(_ string, argv, _ []string, _ io.Reader, _, _ io.Writer) error {
			path = argv[1]
			if b, e := os.ReadFile(path); e == nil {
				content = string(b)
			}
			if fi, e := os.Stat(path); e == nil {
				mode = fi.Mode().Perm()
			}
			return spawnErr
		},
	}
	c := cmdIO{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, env: func(string) string { return "" }}
	err = runSecrets([]string{"exec", "--", os.Args[0], "{{secret-file:KEY}}"}, c, d)
	return
}

func TestSecretsExecSecretFileLivesOnlyWhileTheChildRuns(t *testing.T) {
	value := strings.Repeat("Qv", 4) + "-file-" + strings.Repeat("7", 3)
	for name, spawnErr := range map[string]error{"success": nil, "failure": errSpawnBoom} {
		t.Run(name, func(t *testing.T) {
			path, content, mode, execCalled, err := fileRun(t, value, spawnErr)
			if !errors.Is(err, spawnErr) {
				t.Errorf("err = %v, want %v", err, spawnErr)
			}
			if execCalled {
				t.Error("the process was replaced: the file could not be removed")
			}
			if content != value {
				t.Errorf("the child saw %d bytes, want the %d of the value", len(content), len(value))
			}
			if runtime.GOOS != "windows" && mode != 0o600 {
				t.Errorf("mode = %o, want 600", mode)
			}
			if _, e := os.Stat(path); !errors.Is(e, os.ErrNotExist) {
				t.Errorf("the file outlived the child: %v", e)
			}
		})
	}
}
