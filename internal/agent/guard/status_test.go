package guard

import (
	"reflect"
	"strings"
	"testing"
)

func TestStatusNamesPresetProtectedPathsAndAllowList(t *testing.T) {
	levels, _ := PresetLevels("balanced")
	var global strings.Builder
	for _, r := range Rules() {
		global.WriteString("level " + r + " " + levels[r] + "\n")
	}
	global.WriteString("protect ~/keys\n")
	o := polOpts(map[string]string{
		globalPolicy:  global.String(),
		projectPolicy: "level docker-prune deny\nprotect *.pem\n",
		"/home/u/.config/aval/private/guard.allow": "# mine\nrm -rf /tmp/x\n",
	})
	got := Status("/work/proj", o)
	if got.Preset != "balanced" {
		t.Errorf("Preset = %q, want balanced (a project level does not change the global preset)", got.Preset)
	}
	if want := []Protected{{"/home/u/keys", "global"}, {"*.pem", "project"}}; !reflect.DeepEqual(got.Protected, want) {
		t.Errorf("Protected = %v, want %v", got.Protected, want)
	}
	if want := []string{"rm -rf /tmp/x"}; !reflect.DeepEqual(got.Allowed, want) {
		t.Errorf("Allowed = %v, want %v", got.Allowed, want)
	}
	if len(got.Rules) != len(Rules()) {
		t.Errorf("%d rules, want %d", len(got.Rules), len(Rules()))
	}
}

func TestStatusHasNoPresetForAPolicyThatMatchesNone(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"one level off": {globalPolicy: "level docker-prune allow\nlevel kubectl-delete allow\n"},
		// The built-in levels differ from strict on secrets-push.
		"no policy": {},
	} {
		if got := Status("", polOpts(files)); got.Preset != "" {
			t.Errorf("%s: Preset = %q, want none", name, got.Preset)
		}
	}
}
