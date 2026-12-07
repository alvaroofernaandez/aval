package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

// secretsFake is what the secrets view reads: a manifest, a keychain (a
// secrets.Memory, reached only through List) and the guard levels. Every
// level write is recorded.
type secretsFake struct {
	entries []secrets.Entry
	manErr  error
	store   *secrets.Memory
	listErr error
	rules   []GuardRule
	sets    []string // "rule level", in order
	setErr  error
}

const secretsValue = "s3cr3t-value-never-shown"

func newSecretsFake() *secretsFake {
	st := secrets.NewMemory()
	_ = st.Set("API_TOKEN", secretsValue)
	return &secretsFake{
		entries: []secrets.Entry{
			{Var: "API_TOKEN", Name: "API_TOKEN"},
			{Var: "DB_PASS", Name: "DB_PASS", Pending: "staging database"},
			{Var: "SENTRY", Name: "SENTRY_DSN"},
		},
		store: st,
		rules: []GuardRule{
			{Rule: "docker-prune", Level: "deny", Layer: "built-in"},
			{Rule: "kubectl-delete", Level: "ask", Layer: "global"},
			{Rule: "secret-read", Level: "deny", Layer: "project"},
		},
	}
}

func (f *secretsFake) services() Services {
	return Services{
		tr:              testTr,
		GuardLevels:     []string{"deny", "ask", "allow"},
		SecretsManifest: func() ([]secrets.Entry, error) { return f.entries, f.manErr },
		SecretNames: func() ([]string, error) {
			if f.listErr != nil {
				return nil, f.listErr
			}
			return f.store.List()
		},
		GuardRules: func() []GuardRule { return append([]GuardRule(nil), f.rules...) },
		SetGuardLevel: func(rule, level string) error {
			f.sets = append(f.sets, rule+" "+level)
			if f.setErr != nil {
				return f.setErr
			}
			for i := range f.rules {
				if f.rules[i].Rule == rule {
					f.rules[i].Level, f.rules[i].Layer = level, "global"
				}
			}
			return nil
		},
	}
}

func secretsApp(t *testing.T, f *secretsFake) App {
	t.Helper()
	ch := chrome{tr: testTr, theme: goldenTheme(t, true), version: "0.3.0", platform: "macOS (arm64)", width: 80, height: 40}
	ctor, ok := viewFor(viewSecrets)
	if !ok {
		t.Fatal("no view registered under secrets")
	}
	a, _ := routerStep(newApp(ch, Services{}, newFake("hub")), pushMsg{ctor(f.services())})
	return a
}

// rowOf is the rendered line that holds s, trimmed.
func rowOf(out, s string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, s) {
			return strings.Join(strings.Fields(l), " ")
		}
	}
	return ""
}

func TestSecretsViewShowsEachState(t *testing.T) {
	out := renderModelAt(secretsApp(t, newSecretsFake()), 80, 40)
	for name, want := range map[string]string{
		"API_TOKEN":      "API_TOKEN √ in the keychain",
		"DB_PASS":        "DB_PASS ! pending: staging database",
		"SENTRY_DSN":     "SENTRY_DSN × missing",
		"docker-prune":   "docker-prune deny built-in",
		"kubectl-delete": "kubectl-delete ask global",
		"secret-read":    "secret-read deny project",
	} {
		if got := rowOf(out, name); !strings.HasSuffix(got, want) {
			t.Errorf("%s row = %q, want it to end with %q:\n%s", name, got, want, out)
		}
	}
}

func TestSecretsViewNeverShowsAValue(t *testing.T) {
	if out := renderModelAt(secretsApp(t, newSecretsFake()), 120, 40); strings.Contains(out, secretsValue) {
		t.Errorf("the view shows a value:\n%s", out)
	}
}

// A keychain that cannot list names says so; it never calls a secret missing.
func TestSecretsViewListErrorIsNotMissing(t *testing.T) {
	f := newSecretsFake()
	f.listErr = errors.New("keychain is locked")
	out := renderModelAt(secretsApp(t, f), 80, 40)
	if got := rowOf(out, "API_TOKEN"); !strings.HasSuffix(got, "API_TOKEN ! not listed") {
		t.Errorf("API_TOKEN row = %q, want not listed:\n%s", got, out)
	}
	if got := rowOf(out, "DB_PASS"); !strings.HasSuffix(got, "! pending: staging database") {
		t.Errorf("a pending secret stays pending: %q", got)
	}
	if !strings.Contains(out, "keychain is locked") {
		t.Errorf("the cause is not shown:\n%s", out)
	}
}

func TestSecretsViewManifestErrorAndEmpty(t *testing.T) {
	f := newSecretsFake()
	f.manErr = errors.New("line 3 is not VAR=NAME")
	out := renderModelAt(secretsApp(t, f), 80, 40)
	if !strings.Contains(out, "× Cannot read .aval/secrets.manifest") || !strings.Contains(out, "line 3 is not VAR=NAME") {
		t.Errorf("manifest error not shown:\n%s", out)
	}
	if rowOf(out, "docker-prune") == "" {
		t.Errorf("the guard rules still show:\n%s", out)
	}
	f = newSecretsFake()
	f.entries = nil
	if out := renderModelAt(secretsApp(t, f), 80, 40); !strings.Contains(out, "No secrets declared in .aval/secrets.manifest.") {
		t.Errorf("empty manifest not said:\n%s", out)
	}
}

// Nothing is read before the view opens, and opening it writes nothing.
func TestSecretsViewReadsOnOpenAndWritesNothing(t *testing.T) {
	f := newSecretsFake()
	reads := 0
	svc := f.services()
	man := svc.SecretsManifest
	svc.SecretsManifest = func() ([]secrets.Entry, error) { reads++; return man() }
	ctor, _ := viewFor(viewSecrets)
	s := ctor(svc)
	if reads != 1 {
		t.Errorf("opening read the manifest %d times, want 1", reads)
	}
	a := newApp(chrome{tr: testTr, theme: goldenTheme(t, true), width: 80, height: 40}, Services{}, newFake("hub"))
	a, _ = routerStep(a, pushMsg{s})
	_ = renderModelAt(a, 80, 40)
	if len(f.sets) != 0 {
		t.Errorf("opening wrote levels: %v", f.sets)
	}
}
