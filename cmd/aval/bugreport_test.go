package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// planted values are assembled at run time so no scanner flags this file.
var (
	plantedToken = "ghp_" + strings.Repeat("Q7x", 12)
	plantedUser  = "zelda"
)

// bugreportHome is a scratch HOME holding a guard deny record that carries a
// token, the home path and the user name, and a relay metrics line.
func bugreportHome(t *testing.T) (home string, env map[string]string) {
	t.Helper()
	home = t.TempDir()
	env = withHomeVars(map[string]string{"HOME": home, "PATH": "", "USER": plantedUser})
	priv := filepath.Join(home, ".config", "aval", "private")
	if err := os.MkdirAll(priv, 0o700); err != nil {
		t.Fatal(err)
	}
	deny := "rule\texact\tcat " + filepath.Join(home, "x") + " --note " + plantedUser + " token=" + plantedToken + "\n"
	if err := os.WriteFile(filepath.Join(priv, "guard.last-deny"), []byte(deny), 0o600); err != nil {
		t.Fatal(err)
	}
	return home, env
}

func runBugreportIn(t *testing.T, env map[string]string, args ...string) (string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	args = append([]string{"--repo", t.TempDir(), "bugreport"}, args...)
	err := dispatch(args, cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, env: envMap(env), prober: presentProber("git")})
	return out.String(), err
}

func readArchive(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		out[h.Name] = string(b)
	}
}

func TestBugreportArchiveHoldsNoSecretAndNoPersonalPath(t *testing.T) {
	home, env := bugreportHome(t)
	archive := filepath.Join(t.TempDir(), "out.tar.gz")
	if _, err := runBugreportIn(t, env, "--out", archive); err != nil {
		t.Fatal(err)
	}
	files := readArchive(t, archive)
	for _, want := range []string{"version.txt", "deps.json", "unavailable.txt", "logs/guard-last-deny.txt"} {
		if _, ok := files[want]; !ok {
			t.Errorf("member %q missing; have %v", want, keys(files))
		}
	}
	for name, body := range files {
		for _, bad := range []string{plantedToken, home, plantedUser} {
			if strings.Contains(body, bad) {
				t.Errorf("%s holds %q", name, bad)
			}
		}
	}
}

func TestBugreportPreviewWritesNothing(t *testing.T) {
	_, env := bugreportHome(t)
	dir := t.TempDir()
	archive := filepath.Join(dir, "out.tar.gz")
	out, err := runBugreportIn(t, env, "--preview", "--out", archive)
	if err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("preview wrote %d file(s)", len(entries))
	}
	if !strings.Contains(out, "version.txt") || strings.Contains(out, plantedToken) {
		t.Errorf("preview index wrong: %s", out)
	}
}

func TestBugreportNoLogsDropsTheLogMembers(t *testing.T) {
	_, env := bugreportHome(t)
	archive := filepath.Join(t.TempDir(), "out.tar.gz")
	if _, err := runBugreportIn(t, env, "--no-logs", "--out", archive); err != nil {
		t.Fatal(err)
	}
	for name := range readArchive(t, archive) {
		if strings.HasPrefix(name, "logs/") {
			t.Errorf("--no-logs kept %s", name)
		}
	}
}

func TestBugreportListsManagedFilesByHashNotContent(t *testing.T) {
	_, kv := bugreportHome(t)
	repo := t.TempDir()
	manifest := "[git]\nlabel = Git\ndetail = d\nplatforms = all\n\nhome/gitconfig  .gitconfig\n"
	if err := os.WriteFile(filepath.Join(repo, "install.manifest"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "home"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "home", "gitconfig"), []byte("PRIVATE-CONTENT"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "out.tar.gz")
	var out, errb bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, env: envMap(kv), prober: presentProber("git")}
	if err := dispatch([]string{"--repo", repo, "bugreport", "--out", archive}, c); err != nil {
		t.Fatal(err)
	}
	files := readArchive(t, archive)
	got := files["managed-files.txt"]
	if !strings.Contains(got, "~/.gitconfig") || strings.Contains(got, "PRIVATE-CONTENT") || strings.Contains(got, repo) {
		t.Errorf("managed-files.txt = %q", got)
	}
	if _, ok := files["doctor.json"]; !ok {
		t.Errorf("doctor.json missing; have %v", keys(files))
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
