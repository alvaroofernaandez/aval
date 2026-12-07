package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestParseManifest(t *testing.T) {
	got, err := ParseManifest("# c\n\nGH=github_token\n  API_KEY = api.key \n")
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{{Var: "GH", Name: "github_token"}, {Var: "API_KEY", Name: "api.key"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseManifestRejectsBadLines(t *testing.T) {
	for _, in := range []string{"NOEQUALS", "A=", "=B", "A B=C", "A=b c"} {
		if _, err := ParseManifest(in); !errors.Is(err, ErrInvalidManifest) {
			t.Errorf("%q: err = %v, want ErrInvalidManifest", in, err)
		}
	}
}

func TestProjectRootWalksUpToGit(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := ProjectRoot(sub); got != root {
		t.Errorf("ProjectRoot = %q, want %q", got, root)
	}
	bare := t.TempDir()
	if got := ProjectRoot(bare); got != bare {
		t.Errorf("without .git ProjectRoot = %q, want the dir itself", got)
	}
}

func TestLoadManifestMissingIsEmpty(t *testing.T) {
	es, err := LoadManifest(t.TempDir())
	if err != nil || len(es) != 0 {
		t.Errorf("got %v, %v; want empty, nil", es, err)
	}
}

func TestExprs(t *testing.T) {
	got := Exprs([]Entry{{Var: "A", Name: "b"}})
	if !slices.Equal(got, []string{"A=b"}) {
		t.Errorf("got %v", got)
	}
}

const envSentinel = "val-SENTINEL-987"

func TestImportEnv(t *testing.T) {
	root := t.TempDir()
	envPath := filepath.Join(root, ".env")
	src := "# note\nexport TOKEN=" + envSentinel + "\nQ=\"quoted val\"\nEMPTY=\n"
	if err := os.WriteFile(envPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "bk")
	store := NewMemory()

	got, err := ImportEnv(store, root, envPath, backup)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Entry{{Var: "TOKEN", Name: "TOKEN"}, {Var: "Q", Name: "Q"}, {Var: "EMPTY", Name: "EMPTY"}}; !slices.Equal(got, want) {
		t.Errorf("entries %v, want %v", got, want)
	}
	if v, _ := store.Get("TOKEN"); v != envSentinel {
		t.Errorf("keychain TOKEN = %q", v)
	}
	if v, _ := store.Get("Q"); v != "quoted val" {
		t.Errorf("keychain Q = %q", v)
	}
	if _, err := os.Stat(envPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf(".env still there: %v", err)
	}
	man, err := os.ReadFile(ManifestPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(man), envSentinel) || strings.Contains(string(man), "quoted val") {
		t.Error("manifest holds a value")
	}
	es, err := LoadManifest(root)
	if err != nil || !slices.Equal(es, got) {
		t.Errorf("manifest %v, %v; want %v", es, err, got)
	}
	files, _ := filepath.Glob(filepath.Join(backup, "*"))
	if len(files) != 1 {
		t.Fatalf("backup files = %v", files)
	}
	info, _ := os.Stat(files[0])
	// Windows has no POSIX file modes.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("backup mode %v, want 0600", info.Mode().Perm())
	}
	bk, _ := os.ReadFile(files[0])
	if strings.Contains(string(bk), envSentinel) || !strings.Contains(string(bk), "<keychain:TOKEN>") {
		t.Errorf("backup not redacted: %q", bk)
	}
}

func TestImportEnvKeepsExistingEntries(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(ManifestPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ManifestPath(root), []byte("OLD=old_name\nA=stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(root, ".env")
	_ = os.WriteFile(envPath, []byte("A=1\n"), 0o644)
	if _, err := ImportEnv(NewMemory(), root, envPath, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	es, _ := LoadManifest(root)
	if want := []Entry{{Var: "OLD", Name: "old_name"}, {Var: "A", Name: "A"}}; !slices.Equal(es, want) {
		t.Errorf("got %v, want %v", es, want)
	}
}

func TestImportEnvBadKeyChangesNothing(t *testing.T) {
	root := t.TempDir()
	envPath := filepath.Join(root, ".env")
	_ = os.WriteFile(envPath, []byte("GOOD=1\nBAD KEY=2\n"), 0o644)
	store := NewMemory()
	if _, err := ImportEnv(store, root, envPath, t.TempDir()); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("err = %v, want ErrInvalidName", err)
	}
	if _, err := os.Stat(envPath); err != nil {
		t.Errorf(".env removed: %v", err)
	}
	if names, _ := store.List(); len(names) != 0 {
		t.Errorf("keychain written: %v", names)
	}
}
