package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
	"github.com/alvaroofernaandez/aval/internal/ui"
)

// secretsProject is a git project with a manifest and a project policy,
// entered as the current folder, and a private global policy under home.
func secretsProject(t *testing.T, home string) (global, proj string) {
	t.Helper()
	dir := t.TempDir()
	for p, text := range map[string]string{
		".git/HEAD":              "ref: refs/heads/main\n",
		".aval/secrets.manifest": "API_TOKEN=API_TOKEN\nDB_PASS=DB_PASS # pending: staging\nprod: DATABASE_URL=DB_PROD\n",
		".aval/guard.policy":     "level kubectl-delete deny\n",
	} {
		writeTestFile(t, filepath.Join(dir, p), text)
	}
	global = filepath.Join(home, ".config", "aval", "private", "guard.policy")
	writeTestFile(t, global, "level docker-prune allow\nlevel kubectl-delete allow\n")
	t.Chdir(dir)
	return global, filepath.Join(dir, ".aval", "guard.policy")
}

func writeTestFile(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// listOnly is a keychain whose values must never be read.
type listOnly struct {
	*secrets.Memory
	t *testing.T
}

func (s listOnly) Get(name string) (string, error) {
	s.t.Errorf("the hub read the value of %s", name)
	return "", secrets.ErrNotFound
}

// Opening the secrets view from the hub leaves HOME (the global policy
// included) and the project (its manifest and policy) byte-identical, reads
// no value and makes no network call.
func TestOpeningTheSecretsViewWritesNothing(t *testing.T) {
	home, _ := hubFixture(t)
	t.Setenv("AVAL_PRIVATE_DIR", "")
	orig := http.DefaultTransport
	http.DefaultTransport = failTransport{t}
	t.Cleanup(func() { http.DefaultTransport = orig })
	global, _ := secretsProject(t, home)
	proj, _ := os.Getwd()
	store := listOnly{secrets.NewMemory(), t}
	_ = store.Set("API_TOKEN", "value")
	beforeHome, beforeProj := hashTree(t, home), hashTree(t, proj)

	var shown string
	e := fakeEnv(true, "xterm-256color", func(m tea.Model) (tea.Model, error) {
		m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 40})
		m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
		m = pump(m, cmd)
		shown = m.View()
		return drive(t, m)
	})
	e.secrets = func() secrets.Store { return store }
	if err := runBare(io.Discard, "", uiFlags{Lang: "en"}, e); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"API_TOKEN", "in the keychain", "docker-prune", "global"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the secrets view did not open with %q:\n%s", want, shown)
		}
	}
	if got := hashTree(t, home); got != beforeHome {
		t.Errorf("HOME changed (%s):\nbefore:\n%s\nafter:\n%s", global, beforeHome, got)
	}
	if got := hashTree(t, proj); got != beforeProj {
		t.Errorf("the project changed:\nbefore:\n%s\nafter:\n%s", beforeProj, got)
	}
}

func TestHubSecretsServicesReadTheProjectAndWriteTheGlobalPolicy(t *testing.T) {
	home, _ := hubFixture(t)
	t.Setenv("AVAL_PRIVATE_DIR", "")
	global, proj := secretsProject(t, home)
	store := secrets.NewMemory()
	_ = store.Set("API_TOKEN", "value")
	e := fakeEnv(true, "xterm", nil)
	e.secrets = func() secrets.Store { return store }
	svc, closeFn := hubServices(e, home, "", uiSettings{})
	defer closeFn()

	es, err := svc.SecretsManifest()
	if err != nil || len(es) != 3 || es[1].Pending != "staging" || es[2] != (secrets.Entry{Var: "DATABASE_URL", Name: "DB_PROD", Env: "prod"}) {
		t.Errorf("manifest = %+v, %v", es, err)
	}
	if names, err := svc.SecretNames(); err != nil || !slices.Equal(names, []string{"API_TOKEN"}) {
		t.Errorf("names = %v, %v", names, err)
	}
	rules := svc.GuardRules()
	for _, want := range []ui.GuardRule{{Rule: "docker-prune", Level: "allow", Layer: "global"}, {Rule: "kubectl-delete", Level: "deny", Layer: "project"}, {Rule: "secrets-prod", Level: "ask", Layer: "built-in"}} {
		if !slices.Contains(rules, want) {
			t.Errorf("rules %v lack %+v", rules, want)
		}
	}
	if err := svc.SetGuardLevel("docker-prune", "ask"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(global); string(b) != "level docker-prune ask\nlevel kubectl-delete allow\n" {
		t.Errorf("global policy = %q", b)
	}
	if b, _ := os.ReadFile(proj); string(b) != "level kubectl-delete deny\n" {
		t.Errorf("the project policy changed: %q", b)
	}
	if !slices.Equal(svc.GuardLevels, []string{"deny", "ask", "allow"}) {
		t.Errorf("levels = %v", svc.GuardLevels)
	}
}
