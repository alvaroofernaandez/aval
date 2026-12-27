package guard

import (
	"errors"
	"maps"
	"strings"
	"testing"
)

// presetGolden is the documented level of every rule per preset. Changing a
// preset means changing this table and docs/guide.md together.
var presetGolden = map[string]map[string]string{
	"strict": {
		"rm-outside-roots": "deny", "git-force-push": "deny", "sql-destructive": "deny",
		"docker-prune": "deny", "heavy-job": "deny", "kubectl-delete": "deny", "pipe-to-shell": "deny",
		"secret-read": "deny", "env-dump": "deny", "guard-write": "deny", "secrets-push": "deny", "secrets-prod": "ask",
	},
	"balanced": {
		"rm-outside-roots": "deny", "git-force-push": "deny", "sql-destructive": "deny",
		"docker-prune": "ask", "heavy-job": "deny", "kubectl-delete": "ask", "pipe-to-shell": "ask",
		"secret-read": "deny", "env-dump": "deny", "guard-write": "deny", "secrets-push": "ask", "secrets-prod": "ask",
	},
	"relaxed": {
		"rm-outside-roots": "ask", "git-force-push": "ask", "sql-destructive": "ask",
		"docker-prune": "allow", "heavy-job": "deny", "kubectl-delete": "ask", "pipe-to-shell": "ask",
		"secret-read": "deny", "env-dump": "deny", "guard-write": "deny", "secrets-push": "ask", "secrets-prod": "ask",
	},
}

func TestPresetLevelsGolden(t *testing.T) {
	for name, want := range presetGolden {
		got, ok := PresetLevels(name)
		if !ok || !maps.Equal(got, want) {
			t.Errorf("%s: PresetLevels = %v, %v; want %v", name, got, ok, want)
		}
	}
	if _, ok := PresetLevels("nope"); ok {
		t.Error("an unknown preset was found")
	}
}

func TestPresetsCoverEveryRule(t *testing.T) {
	for name := range presetGolden {
		got, _ := PresetLevels(name)
		for _, r := range Rules() {
			if got[r] == "" {
				t.Errorf("%s sets no level for %s", name, r)
			}
		}
	}
}

func TestApplyPresetKeepsProtectAndComments(t *testing.T) {
	got, err := ApplyPreset("# mine\nprotect ~/.kube\nlevel docker-prune deny\n", "relaxed")
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParsePolicy(got, "/home/u", "")
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(p.Levels, presetGolden["relaxed"]) || len(p.Paths) != 1 || !strings.HasPrefix(got, "# mine\n") {
		t.Errorf("result = %q", got)
	}
}

func TestApplyPresetUnknown(t *testing.T) {
	if _, err := ApplyPreset("", "nope"); !errors.Is(err, ErrPreset) {
		t.Errorf("err = %v, want ErrPreset", err)
	}
}

// A preset only writes the private global policy: a project policy still
// tightens it, and the rules that guard secrets and the policy stay deny.
func TestRelaxedPresetNeverWeakensTheProjectLayer(t *testing.T) {
	global, err := ApplyPreset("", "relaxed")
	if err != nil {
		t.Fatal(err)
	}
	o := polOpts(map[string]string{globalPolicy: global, projectPolicy: "level docker-prune deny\n"})
	if got := decision(runHook(payload("Bash", pruneCmd), o)); got != "deny" {
		t.Errorf("project deny under relaxed = %s, want deny", got)
	}
	o = polOpts(map[string]string{globalPolicy: global})
	if got := decision(runHook(payload("Bash", pruneCmd), o)); got != "allow" {
		t.Errorf("relaxed docker-prune = %s, want allow", got)
	}
}

func TestSetLevelReplacesOrAppends(t *testing.T) {
	got, err := SetLevel("# mine\nlevel docker-prune ask\nprotect *.pem\n", "docker-prune", "allow")
	if err != nil || got != "# mine\nlevel docker-prune allow\nprotect *.pem\n" {
		t.Errorf("replace: %q, %v", got, err)
	}
	got, err = SetLevel("# mine", "secret-read", "ask")
	if err != nil || got != "# mine\nlevel secret-read ask\n" {
		t.Errorf("append: %q, %v", got, err)
	}
	got, err = SetLevel("", "secret-read", "deny")
	if err != nil || got != "level secret-read deny\n" {
		t.Errorf("empty: %q, %v", got, err)
	}
}

func TestSetLevelRejectsWhatTheLoaderWouldIgnore(t *testing.T) {
	for _, c := range [][2]string{{"nope", "ask"}, {"docker-prune", "maybe"}, {"", "ask"}} {
		if _, err := SetLevel("", c[0], c[1]); !errors.Is(err, ErrPolicy) {
			t.Errorf("%v: err = %v, want ErrPolicy", c, err)
		}
	}
}

func TestAddProtect(t *testing.T) {
	got, err := AddProtect("level docker-prune ask\n", "~/.kube", "/home/u")
	if err != nil || got != "level docker-prune ask\nprotect ~/.kube\n" {
		t.Errorf("got %q, %v", got, err)
	}
	again, _ := AddProtect(got, "~/.kube", "/home/u")
	if again != got {
		t.Errorf("a repeated path was added twice: %q", again)
	}
	for _, bad := range []string{"", "[", "relative/dir", "two words"} {
		if _, err := AddProtect("", bad, "/home/u"); !errors.Is(err, ErrPolicy) {
			t.Errorf("%q: err = %v, want ErrPolicy", bad, err)
		}
	}
}

func TestAddAllow(t *testing.T) {
	got, err := AddAllow("# mine\nrm -rf /opt/a\n", "  rm   -rf /opt/b ")
	if err != nil || got != "# mine\nrm -rf /opt/a\nrm -rf /opt/b\n" {
		t.Errorf("got %q, %v", got, err)
	}
	again, _ := AddAllow(got, "rm -rf /opt/b")
	if again != got {
		t.Errorf("a repeated command was added twice: %q", again)
	}
	for _, bad := range []string{"", "   ", "# comment", "a\nb"} {
		if _, err := AddAllow("", bad); !errors.Is(err, ErrPolicy) {
			t.Errorf("%q: err = %v, want ErrPolicy", bad, err)
		}
	}
}

func TestRulesListsEveryRuleOnce(t *testing.T) {
	got := Rules()
	if len(got) != len(ruleText) {
		t.Fatalf("Rules() = %v, want %d ids", got, len(ruleText))
	}
	for i := 1; i < len(got); i++ {
		if got[i-1] >= got[i] {
			t.Errorf("not sorted or repeated: %v", got)
		}
	}
}
