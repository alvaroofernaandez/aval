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
