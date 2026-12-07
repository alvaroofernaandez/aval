package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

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
		".aval/secrets.manifest": "API_TOKEN=API_TOKEN\nDB_PASS=DB_PASS # pending: staging\n",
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
	if err != nil || len(es) != 2 || es[1].Pending != "staging" {
		t.Errorf("manifest = %+v, %v", es, err)
	}
	if names, err := svc.SecretNames(); err != nil || !slices.Equal(names, []string{"API_TOKEN"}) {
		t.Errorf("names = %v, %v", names, err)
	}
	rules := svc.GuardRules()
	for _, want := range []ui.GuardRule{{Rule: "docker-prune", Level: "allow", Layer: "global"}, {Rule: "kubectl-delete", Level: "deny", Layer: "project"}} {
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
