package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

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
			{Var: "DATABASE_URL", Name: "DB_PROD", Env: "prod"},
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

func secretsApp(t *testing.T, f *secretsFake) App { return secretsAppTier(t, f, true) }

func secretsAppTier(t *testing.T, f *secretsFake, unicode bool) App {
	t.Helper()
	ch := chrome{tr: testTr, theme: goldenTheme(t, unicode), version: "0.3.0", platform: "macOS (arm64)", width: 80, height: 40}
	ctor, ok := viewFor(viewSecrets)
	if !ok {
		t.Fatal("no view registered under secrets")
	}
	a, _ := routerStep(newApp(ch, Services{}, newFake("hub")), pushMsg{ctor(f.services())})
	return a
}

func init() {
	goldenViews = append(goldenViews, struct {
		name  string
		build func(t *testing.T, unicode bool) tea.Model
	}{"secrets", func(t *testing.T, unicode bool) tea.Model {
		return secretsAppTier(t, newSecretsFake(), unicode)
	}})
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

// A `prod:` or `dev:` manifest line shows its environment beside its state;
// an unmarked one shows none.
func TestSecretsViewTagsAnEnvironmentEntry(t *testing.T) {
	f := newSecretsFake()
	f.entries = append(f.entries, secrets.Entry{Var: "STRIPE", Name: "STRIPE_TEST", Env: "dev"})
	_ = f.store.Set("STRIPE_TEST", secretsValue)
	out := renderModelAt(secretsApp(t, f), 80, 40)
	for name, want := range map[string]string{
		"DB_PROD":     "DB_PROD × missing prod",
		"STRIPE_TEST": "STRIPE_TEST √ in the keychain dev",
		"API_TOKEN":   "API_TOKEN √ in the keychain",
	} {
		if got := rowOf(out, name); got != want {
			t.Errorf("row of %s = %q, want %q", name, got, want)
		}
	}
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

// pressKeys sends each key to a, in order.
func pressKeys(a App, keys ...string) App {
	for _, k := range keys {
		m := key(k)
		if k == "esc" {
			m = escKey()
		}
		a, _ = routerStep(a, m)
	}
	return a
}

// A level changes only through the confirm step, which opens on Cancel and
// names the undo; Cancel and esc write nothing.
func TestSecretsViewWritesALevelOnlyAfterTheConfirm(t *testing.T) {
	f := newSecretsFake()
	a := pressKeys(secretsApp(t, f), "right")
	if got := rowOf(renderModelAt(a, 80, 40), "docker-prune"); !strings.HasSuffix(got, "docker-prune ask built-in") {
		t.Errorf("picked row = %q, want ask", got)
	}
	a = pressKeys(a, "enter")
	out := renderModelAt(a, 80, 40)
	for _, want := range []string{"Set docker-prune to ask", "Undo: aval guard level docker-prune deny"} {
		if !strings.Contains(out, want) {
			t.Errorf("confirm lacks %q:\n%s", want, out)
		}
	}
	a = pressKeys(a, "enter", "enter", "esc")
	if len(f.sets) != 0 {
		t.Fatalf("Cancel or esc wrote: %v", f.sets)
	}
	a = pressKeys(a, "enter", "up", "enter")
	if got := strings.Join(f.sets, ","); got != "docker-prune ask" {
		t.Fatalf("writes = %q, want docker-prune ask", got)
	}
	out = renderModelAt(a, 80, 40)
	if got := rowOf(out, "docker-prune"); !strings.HasSuffix(got, "docker-prune ask global") {
		t.Errorf("after the write the row is %q, want the reloaded level:\n%s", got, out)
	}
	if !strings.Contains(out, "√ docker-prune is now ask") {
		t.Errorf("no done line:\n%s", out)
	}
}

func TestSecretsViewEnterWithoutAChangeAsksNothing(t *testing.T) {
	a := pressKeys(secretsApp(t, newSecretsFake()), "right", "left", "enter")
	if out := renderModelAt(a, 80, 40); strings.Contains(out, "Set docker-prune") {
		t.Errorf("enter on the current level opened a confirm:\n%s", out)
	}
}

func TestSecretsViewWriteErrorIsShown(t *testing.T) {
	f := newSecretsFake()
	f.setErr = errors.New("disk is full")
	out := renderModelAt(pressKeys(secretsApp(t, f), "down", "right", "enter", "up", "enter"), 80, 40)
	if !strings.Contains(out, "× Cannot set kubectl-delete") || !strings.Contains(out, "disk is full") {
		t.Errorf("write error not shown:\n%s", out)
	}
}

// A level the project policy set is tighter than the rest, and only that file
// can change it (ADR 0012): the hub offers no change and says why.
func TestSecretsViewProjectLevelIsLocked(t *testing.T) {
	f := newSecretsFake()
	a := pressKeys(secretsApp(t, f), "down", "down")
	for _, b := range a.top().keys() {
		if b.action == actPrev || b.action == actNext {
			t.Errorf("a project rule offers %v", b.keys)
		}
	}
	a = pressKeys(a, "right", "enter", "enter")
	out := renderModelAt(a, 80, 40)
	if len(f.sets) != 0 {
		t.Errorf("a project rule was written: %v", f.sets)
	}
	if !strings.Contains(out, ".aval/guard.policy") || !strings.Contains(out, "only tighten") {
		t.Errorf("the lock is not explained:\n%s", out)
	}
}

// The hub lists Secrets, opened by e even without a repo; starting the hub
// reads none of the view's services, opening the view does.
func TestHubOpensSecretsByItsLetterAndReadsNothingAtStart(t *testing.T) {
	fs, reads := newSecretsFake().services(), 0
	svc := hubServices()
	svc.Repo, svc.RepoErr = "", errors.New("no checkout")
	svc.GuardLevels = fs.GuardLevels
	svc.SecretsManifest = func() ([]secrets.Entry, error) { reads++; return fs.SecretsManifest() }
	svc.SecretNames = func() ([]string, error) { reads++; return fs.SecretNames() }
	svc.GuardRules = func() []GuardRule { reads++; return fs.GuardRules() }
	a := startedHub(t, true, svc)
	if out := renderModelAt(a, 80, 24); !strings.Contains(out, "⊡ Secrets") {
		t.Errorf("the hub has no Secrets entry:\n%s", out)
	}
	if reads != 0 {
		t.Fatalf("starting the hub read the secrets view's services %d times", reads)
	}
	a, _ = routerStep(a, key("e"))
	if out := renderModelAt(a, 80, 40); !strings.Contains(out, "Guard rules") || reads != 3 {
		t.Errorf("e did not open the secrets view (%d reads):\n%s", reads, out)
	}
}

// A short terminal scrolls the body so the cursor rule and the confirm stay
// in view.
func TestSecretsViewKeepsTheCursorRuleInView(t *testing.T) {
	a := pressKeys(secretsApp(t, newSecretsFake()), "up", "up", "right", "enter")
	out := renderModelAt(a, 80, 16)
	if rowOf(out, "kubectl-delete") == "" || !strings.Contains(out, "Cancel") {
		t.Errorf("the cursor rule or the confirm scrolled away:\n%s", out)
	}
}
