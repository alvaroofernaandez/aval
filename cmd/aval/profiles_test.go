package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const profilesManifest = `[a]
label = A
detail = first
platforms = all
x1 .x1
x2 .x2

[b]
label = B
detail = second
platforms = all
y1 .y1

[profile.minimal]
label = Minimal
detail = Only a
groups = a

[profile.web]
label = Web
detail = Both
groups = a b
`

func profilesRepo(t *testing.T, manifestText string) map[string]string {
	t.Helper()
	repo, home := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "install.manifest"), []byte(manifestText), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{"x1", "x2", "y1"} {
		if err := os.WriteFile(filepath.Join(repo, src), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return map[string]string{"HOME": home, "AVAL_REPO": repo, "AVAL_LANG": "en"}
}

func TestProfilesListsEachWithItsDetailAndEntryCount(t *testing.T) {
	r := runIn(t, profilesRepo(t, profilesManifest), "", "profiles")
	if r.code != 0 {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	const want = "minimal  Only a  (2 entries)\nweb      Both    (3 entries)\n"
	if r.stdout != want {
		t.Errorf("stdout = %q, want %q", r.stdout, want)
	}
}

func TestProfilesWritesNothingToHome(t *testing.T) {
	env := profilesRepo(t, profilesManifest)
	runIn(t, env, "", "profiles")
	entries, err := os.ReadDir(env["HOME"])
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("aval profiles wrote %d entries into HOME", len(entries))
	}
}

func TestProfilesWithNoneSaysSo(t *testing.T) {
	r := runIn(t, profilesRepo(t, "[a]\nlabel = A\ndetail = d\nplatforms = all\nx .x\n"), "", "profiles")
	if r.code != 0 || r.stdout == "" {
		t.Errorf("exit %d, stdout %q, want 0 and a one-line note", r.code, r.stdout)
	}
}

// The flag reaches the installer through the install subcommand and through
// the legacy flags-only form, and narrows --yes to the profile's groups.
func TestProfileFlagNarrowsYesInstall(t *testing.T) {
	for _, args := range [][]string{
		{"install", "--yes", "--dry-run", "--profile", "minimal"},
		{"--yes", "--dry-run", "--profile", "minimal"},
	} {
		r := runIn(t, profilesRepo(t, profilesManifest), "", args...)
		if r.code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, r.code, r.stderr)
		}
		if !strings.Contains(r.stdout, "~/.x1") || strings.Contains(r.stdout, "~/.y1") {
			t.Errorf("%v: stdout %q, want group a only", args, r.stdout)
		}
	}
}
