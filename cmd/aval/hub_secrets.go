package main

import (
	"os"

	"github.com/alvaroofernaandez/aval/internal/agent/guard"
	"github.com/alvaroofernaandez/aval/internal/core/secrets"
	"github.com/alvaroofernaandez/aval/internal/i18n"
	"github.com/alvaroofernaandez/aval/internal/ui"
)

// hubServices is everything the hub is given: newHubServices plus the
// secrets view's seam.
func hubServices(e hubEnv, home, repoFlag string, us uiSettings) (ui.Services, func() error) {
	svc, closeFn := newHubServices(e, home, repoFlag, us)
	wireSecrets(&svc, e, home, us.Lang)
	return svc, closeFn
}

// wireSecrets gives the hub's secrets view its reads and its one write. Each
// read runs when the view opens, from the current folder: the manifest, the
// keychain's names (List, never a value) and the guard levels as the hook
// reads them. SetGuardLevel is `aval guard level RULE LEVEL`.
func wireSecrets(svc *ui.Services, e hubEnv, home string, lang i18n.Lang) {
	tr := i18n.New(lang)
	cwd := func() string { d, _ := os.Getwd(); return d }
	svc.SecretsManifest = func() ([]secrets.Entry, error) { return secrets.LoadManifest(secrets.ProjectRoot(cwd())) }
	svc.SecretNames = func() ([]string, error) { return e.secrets().List() }
	svc.GuardRules = func() []ui.GuardRule {
		o := guard.RunOptions{Home: home, Getenv: e.getenv, ReadFile: os.ReadFile, Exists: exists}
		var out []ui.GuardRule
		for _, l := range guard.Levels(cwd(), o) {
			out = append(out, ui.GuardRule(l))
		}
		return out
	}
	svc.SetGuardLevel = func(rule, level string) error {
		w := guardPlan([]string{"level", rule, level}, cmdIO{env: e.getenv}, tr, home, guard.PolicyPath(e.getenv, home), "")
		return guardWrite(w.file, w.edit, tr)
	}
	svc.GuardLevels = []string{guard.LevelDeny, guard.LevelAsk, guard.LevelAllow}
}
