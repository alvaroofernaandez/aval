package guard

import (
	"errors"
	"strings"
	"testing"
)

const (
	globalPolicy = "/home/u/.config/aval/private/guard.policy"
	pruneCmd     = "docker system prune -af"
)

// polOpts is opts, named for the tests that read a policy.
func polOpts(files map[string]string) RunOptions {
	o := opts(files)
	return o
}

func decision(out string) string {
	for _, d := range []string{"deny", "ask"} {
		if strings.Contains(out, `"permissionDecision":"`+d+`"`) {
			return d
		}
	}
	return "allow"
}

func TestRunNoPolicyChangesNothing(t *testing.T) {
	if got := decision(runHook(payload("Bash", pruneCmd), polOpts(nil))); got != "deny" {
		t.Errorf("default level = %s, want deny", got)
	}
}

func TestRunPolicyLevels(t *testing.T) {
	cases := []struct{ policy, want string }{
		{"level docker-prune ask\n", "ask"},
		{"level docker-prune allow\n", "allow"},
		{"# c\n\nlevel docker-prune deny\n", "deny"},
	}
	for _, c := range cases {
		o := polOpts(map[string]string{globalPolicy: c.policy})
		if got := decision(runHook(payload("Bash", pruneCmd), o)); got != c.want {
			t.Errorf("%q: %s, want %s", c.policy, got, c.want)
		}
	}
}

func TestRunAskIsTheExactHookJSON(t *testing.T) {
	o := polOpts(map[string]string{globalPolicy: "level docker-prune ask\n"})
	got := runHook(payload("Bash", pruneCmd), o)
	want := `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":` +
		`"aval guard asks before this command (docker-prune: docker volume or system prune). Command: docker system prune -af."}}` + "\n"
	if got != want {
		t.Errorf("output =\n%s\nwant\n%s", got, want)
	}
}

func TestRunInvalidPolicyNeverRelaxes(t *testing.T) {
	for _, bad := range []string{
		"level docker-prune allow\nbogus line\n",
		"level docker-prune allow\nlevel nope allow\n",
		"level docker-prune maybe\n",
		"level docker-prune\n",
		"protect\n",
		"protect [\n",
		"allow rm -rf /\n",
	} {
		o := polOpts(map[string]string{globalPolicy: bad})
		out := runHook(payload("Bash", pruneCmd), o)
		if decision(out) != "deny" {
			t.Errorf("%q: %s, want deny", bad, decision(out))
		}
		if !strings.Contains(out, "guard.policy is invalid") {
			t.Errorf("%q: the reason does not say the policy was ignored: %s", bad, out)
		}
	}
}

func TestRunUnreadablePolicyNeverRelaxes(t *testing.T) {
	o := polOpts(nil)
	o.ReadFile = func(string) ([]byte, error) { return nil, errors.New("permission denied") }
	out := runHook(payload("Bash", pruneCmd), o)
	if decision(out) != "deny" || !strings.Contains(out, "guard.policy is unreadable") {
		t.Errorf("unreadable policy: %s", out)
	}
}

func TestRunAllowedRuleDoesNotHideAnotherRule(t *testing.T) {
	o := polOpts(map[string]string{globalPolicy: "level rm-outside-roots allow\n"})
	if got := decision(runHook(payload("Bash", "rm -rf /opt/x"), o)); got != "allow" {
		t.Errorf("relaxed rm: %s", got)
	}
	if got := decision(runHook(payload("Bash", "rm -rf /opt/x; git push -f origin main"), o)); got != "deny" {
		t.Errorf("a relaxed rule must not hide a force push: %s", got)
	}
}

func TestRunAskDoesNotHideADenyInTheSameCommand(t *testing.T) {
	files := map[string]string{globalPolicy: "level docker-prune ask\n"}
	if got := decision(runHook(payload("Bash", pruneCmd+"; git push -f origin main"), polOpts(files))); got != "deny" {
		t.Errorf("got %s, want deny", got)
	}
}

func TestRunAllowListStillWinsOverAnAskLevel(t *testing.T) {
	files := map[string]string{globalPolicy: "level docker-prune ask\n", "/home/u/.config/aval/private/guard.allow": pruneCmd + "\n"}
	if got := decision(runHook(payload("Bash", pruneCmd), polOpts(files))); got != "allow" {
		t.Errorf("got %s, want allow", got)
	}
}

func TestRunNeverReadsAPolicyWhenNothingNeedsIt(t *testing.T) {
	o := polOpts(nil)
	o.ReadFile = func(p string) ([]byte, error) { t.Fatalf("read %s on the no-op path", p); return nil, nil }
	for _, c := range []string{"ls", "go test ./...", "git status && rm -rf ./dist", "echo hi | wc -l"} {
		if got := runHook(payload("Bash", c), o); got != "" {
			t.Errorf("%q produced %q", c, got)
		}
	}
}

func TestParsePolicyErrors(t *testing.T) {
	for _, bad := range []string{"nope\n", "level x ask\n", "level rm-outside-roots sometimes\n", "level docker-prune\n", "allow ls\n"} {
		if _, err := ParsePolicy(bad); !errors.Is(err, ErrPolicy) {
			t.Errorf("%q: err = %v, want ErrPolicy", bad, err)
		}
	}
}
