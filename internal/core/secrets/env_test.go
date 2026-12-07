package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const envManifest = "A=a\nprod: DB=db.prod\ndev: DB=db.dev\nB=b # pending: why\nprod:C=c.prod\nrun make deploy\n"

func mustParseEnv(t *testing.T) []Entry {
	t.Helper()
	es, err := ParseManifest(envManifest)
	if err != nil {
		t.Fatal(err)
	}
	return es
}

func TestParseManifestReadsTheEnvironmentPrefix(t *testing.T) {
	got, err := ParseManifest(envManifest)
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{Var: "A", Name: "a"},
		{Var: "DB", Name: "db.prod", Env: "prod"},
		{Var: "DB", Name: "db.dev", Env: "dev"},
		{Var: "B", Name: "b", Pending: "why"},
		{Var: "C", Name: "c.prod", Env: "prod"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	for _, in := range []string{"stage: A=a", "prod: run make", "prod:", "PROD: A=a"} {
		if _, err := ParseManifest(in); !errors.Is(err, ErrInvalidManifest) {
			t.Errorf("%q: err = %v, want ErrInvalidManifest", in, err)
		}
	}
}

// A manifest with no environment saves byte for byte as before.
func TestFormatManifestWithoutEnvironmentsIsUnchanged(t *testing.T) {
	es, err := ParseManifest("# c\nGH=gh\nAPI=api # pending: deploy\n")
	if err != nil {
		t.Fatal(err)
	}
	want := "# aval secrets manifest: ENV_VAR=KEYCHAIN_NAME. Names only, never values.\nGH=gh\nAPI=api # pending: deploy\n"
	if got := FormatManifest(es); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestFormatManifestRoundTripsTheEnvironment(t *testing.T) {
	es, err := ParseManifest(envManifest)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseManifest(FormatManifest(es))
	if err != nil || !slices.Equal(got, es) {
		t.Errorf("round trip = %v, %v; want %v", got, err, es)
	}
}

// Saving through Record, request or set, keeps the marks and the run lines.
func TestRecordKeepsTheEnvironmentMarks(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(ManifestPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ManifestPath(root), []byte(envManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Record(root, "db.prod", "rotate it"); err != nil {
		t.Fatal(err)
	}
	es, _ := LoadManifest(root)
	if i := slices.IndexFunc(es, func(e Entry) bool { return e.Name == "db.prod" }); i < 0 || es[i].Env != "prod" || es[i].Pending != "rotate it" {
		t.Errorf("entries %v: db.prod lost its environment", es)
	}
	if runs, _ := LoadRuns(root); !slices.Equal(runs, []string{"make deploy"}) {
		t.Errorf("runs = %v", runs)
	}
}

func TestImportEnvKeepsAnotherEnvironmentsEntry(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(ManifestPath(root)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ManifestPath(root), []byte("prod: DB=db.prod\nDB=old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(root, ".env")
	_ = os.WriteFile(envPath, []byte("DB=1\n"), 0o644)
	if _, err := ImportEnv(NewMemory(), root, envPath, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	es, _ := LoadManifest(root)
	if want := []Entry{{Var: "DB", Name: "db.prod", Env: "prod"}, {Var: "DB", Name: "DB"}}; !slices.Equal(es, want) {
		t.Errorf("got %v, want %v", es, want)
	}
}

func TestForEnvKeepsUnmarkedAndMatchingEntries(t *testing.T) {
	es := mustParseEnv(t)
	cases := map[string][]string{
		"dev":  {"A=a", "DB=db.dev", "B=b"},
		"prod": {"A=a", "DB=db.prod", "B=b", "C=c.prod"},
	}
	for env, want := range cases {
		if got := Exprs(ForEnv(es, env)); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", env, got, want)
		}
	}
}

func TestInjectedOnlyHoldsTheNamesOfTheEnvironment(t *testing.T) {
	es := mustParseEnv(t)
	if got := InjectedNames(Exprs(ForEnv(es, "prod")), []string{"deploy"}); !slices.Equal(got, []string{"a", "b", "c.prod", "db.prod"}) {
		t.Errorf("prod names = %v", got)
	}
}

// A name the manifest lists only under another environment is refused, from a
// NAME list or a placeholder; a name the manifest does not list is not.
func TestRefuseEnvRefusesAnotherEnvironmentsName(t *testing.T) {
	es := mustParseEnv(t)
	m := NewMemory()
	for _, n := range []string{"a", "db.dev", "db.prod", "c.prod", "free"} {
		_ = m.Set(n, "v")
	}
	s := RefuseEnv(m, es, "dev")
	var ee *EnvError
	if _, err := Injected(s, []string{"c.prod"}, nil); !errors.As(err, &ee) || ee.Name != "c.prod" || ee.Env != "dev" {
		t.Errorf("c.prod in dev: err = %v, want *EnvError", err)
	}
	if _, err := Injected(s, nil, []string{"{{secret:db.prod}}"}); !errors.As(err, &ee) {
		t.Errorf("placeholder db.prod in dev: err = %v, want *EnvError", err)
	}
	if _, err := Injected(s, []string{"a", "db.dev", "free"}, nil); err != nil {
		t.Errorf("dev names: err = %v", err)
	}
	if _, err := Injected(RefuseEnv(m, es, "prod"), []string{"c.prod", "db.prod", "a"}, nil); err != nil {
		t.Errorf("prod names in prod: err = %v", err)
	}
}
