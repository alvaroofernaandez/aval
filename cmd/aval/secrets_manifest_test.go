package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

type manifestRig struct {
	store      *secrets.Memory
	root, home string
	out, errb  bytes.Buffer
	execEnv    []string
	execArgv   []string
	spawn      func(path string, argv, env []string, in io.Reader, out, errw io.Writer) error
}

func newManifestRig(t *testing.T) *manifestRig {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &manifestRig{store: secrets.NewMemory(), root: root, home: t.TempDir()}
}

func (r *manifestRig) run(args ...string) error {
	d := secretsDeps{
		store: r.store,
		dir:   r.root,
		home:  r.home,
		spawn: r.spawn,
		tty:   func(io.Writer) bool { return true },
		exec: func(_ string, argv, env []string) error {
			r.execArgv, r.execEnv = argv, env
			return nil
		},
	}
	c := cmdIO{stdin: strings.NewReader(""), stdout: &r.out, stderr: &r.errb, env: func(string) string { return "" }}
	return runSecrets(args, c, d)
}

func (r *manifestRig) writeManifest(t *testing.T, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(r.root, ".aval"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.root, ".aval", "secrets.manifest"), []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSecretsImportMovesEnvToKeychainAndManifest(t *testing.T) {
	r := newManifestRig(t)
	env := filepath.Join(r.root, ".env")
	if err := os.WriteFile(env, []byte("API_KEY="+sentinel+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.run("import", env); err != nil {
		t.Fatal(err)
	}
	if v, _ := r.store.Get("API_KEY"); v != sentinel {
		t.Errorf("keychain API_KEY = %q", v)
	}
	if _, err := os.Stat(env); !errors.Is(err, os.ErrNotExist) {
		t.Errorf(".env still present: %v", err)
	}
	man, err := os.ReadFile(filepath.Join(r.root, ".aval", "secrets.manifest"))
	if err != nil || strings.Contains(string(man), sentinel) || !strings.Contains(string(man), "API_KEY=API_KEY") {
		t.Errorf("manifest = %q, %v", man, err)
	}
	backups, _ := filepath.Glob(filepath.Join(r.home, ".aval-backup", "secrets", "*", ".env"))
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	if strings.Contains(r.out.String()+r.errb.String(), sentinel) {
		t.Error("import printed a value")
	}
}

func TestSecretsExecWithoutNamesInjectsTheManifest(t *testing.T) {
	r := newManifestRig(t)
	_ = r.store.Set("github_token", sentinel)
	r.writeManifest(t, "GH=github_token\n")
	if err := r.run("exec", "--", "echo", "hi"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(r.execEnv, "GH="+sentinel) {
		t.Errorf("child env lacks the manifest var (%d entries)", len(r.execEnv))
	}
}

func TestSecretsExecManifestMissingSecretFails(t *testing.T) {
	r := newManifestRig(t)
	r.writeManifest(t, "GH=absent\n")
	if err := r.run("exec", "--", "echo"); !errors.Is(err, secrets.ErrNotFound) || r.execArgv != nil {
		t.Errorf("err = %v, argv = %v; want ErrNotFound and no exec", err, r.execArgv)
	}
}
