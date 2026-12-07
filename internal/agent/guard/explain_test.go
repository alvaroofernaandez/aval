package guard

import (
	"path/filepath"
	"testing"
)

func TestExplainNamesRuleLevelAndLayer(t *testing.T) {
	files := map[string]string{
		"/home/u/.config/aval/private/guard.policy": "level docker-prune ask\n",
		"/work/proj/.aval/guard.policy":             "level kubectl-delete deny\n",
	}
	o := opts(files)
	o.Exists = func(p string) bool { return filepath.ToSlash(p) == "/work/proj/.git" }
	for _, tc := range []struct {
		cmd  string
		want Explanation
		ok   bool
	}{
		{"cat .env", Explanation{Rule: ruleSecret, Level: LevelDeny, Layer: "built-in"}, true},
		{"docker system prune -af", Explanation{Rule: ruleDocker, Level: LevelAsk, Layer: "global"}, true},
		{"echo hi", Explanation{}, false},
	} {
		got, ok := Explain(tc.cmd, "/work/proj", o)
		if ok != tc.ok || got != tc.want {
			t.Errorf("Explain(%q) = %+v, %v; want %+v, %v", tc.cmd, got, ok, tc.want, tc.ok)
		}
	}
}

func TestExplainReportsAnAllowListedCommand(t *testing.T) {
	o := opts(map[string]string{"/home/u/.config/aval/private/guard.allow": "rm -rf /\n"})
	got, ok := Explain("rm -rf /", "/work/proj", o)
	if want := (Explanation{Rule: ruleRm, Level: LevelDeny, Layer: "built-in", Allowed: true}); !ok || got != want {
		t.Errorf("Explain = %+v, %v; want %+v", got, ok, want)
	}
}

func TestLevelsAreTheEffectiveLevelOfEveryRule(t *testing.T) {
	o := polOpts(map[string]string{
		globalPolicy:  "level docker-prune allow\nlevel kubectl-delete ask\n",
		projectPolicy: "level kubectl-delete deny\nlevel git-force-push allow\n",
	})
	got := map[string]RuleLevel{}
	for _, l := range Levels("/work/proj/sub", o) {
		got[l.Rule] = l
	}
	if len(got) != len(Rules()) {
		t.Errorf("%d rules, want %d: %v", len(got), len(Rules()), got)
	}
	for _, want := range []RuleLevel{
		{ruleDocker, LevelAllow, "global"},
		{ruleKubectl, LevelDeny, "project"},
		{rulePush, LevelDeny, "built-in"}, // a project policy never relaxes
		{ruleSecretsPush, LevelAsk, "built-in"},
	} {
		if got[want.Rule] != want {
			t.Errorf("%s = %+v, want %+v", want.Rule, got[want.Rule], want)
		}
	}
}
