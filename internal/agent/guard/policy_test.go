package guard

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

const (
	globalPolicy  = "/home/u/.config/aval/private/guard.policy"
	projectPolicy = "/work/proj/.aval/guard.policy"
	pruneCmd      = "docker system prune -af"
	policyBudget  = 10 * time.Millisecond
)

// polOpts is opts plus a repo root at /work/proj (its .git exists).
func polOpts(files map[string]string) RunOptions {
	o := opts(files)
	o.Exists = func(p string) bool { return filepath.ToSlash(p) == "/work/proj/.git" }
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

func TestRunProjectPolicyCanOnlyTighten(t *testing.T) {
	cases := []struct {
		name         string
		global, proj string
		want         string
	}{
		{"cannot relax a built-in deny", "", "level docker-prune allow\n", "deny"},
		{"cannot soften a built-in deny to ask", "", "level docker-prune ask\n", "deny"},
		{"cannot relax a global ask", "level docker-prune ask\n", "level docker-prune allow\n", "ask"},
		{"tightens a global allow to deny", "level docker-prune allow\n", "level docker-prune deny\n", "deny"},
		{"tightens a global allow to ask", "level docker-prune allow\n", "level docker-prune ask\n", "ask"},
		{"leaves a global relax alone", "level docker-prune allow\n", "", "allow"},
	}
	for _, c := range cases {
		files := map[string]string{}
		if c.global != "" {
			files[globalPolicy] = c.global
		}
		if c.proj != "" {
			files[projectPolicy] = c.proj
		}
		if got := decision(runHook(payload("Bash", pruneCmd), polOpts(files))); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestRunProjectPolicyOnlyAppliesInsideARepo(t *testing.T) {
	files := map[string]string{globalPolicy: "level docker-prune allow\n", projectPolicy: "level docker-prune deny\n"}
	o := polOpts(files)
	o.Exists = func(string) bool { return false }
	if got := decision(runHook(payload("Bash", pruneCmd), o)); got != "allow" {
		t.Errorf("no .git found: %s, want allow", got)
	}
	deep := `{"cwd":"/work/proj/a/b","tool_name":"Bash","tool_input":{"command":"` + pruneCmd + `"}}`
	if got := decision(runHook(deep, polOpts(files))); got != "deny" {
		t.Errorf("walk up from a subdirectory: %s, want deny", got)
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

func TestRunInvalidProjectPolicyKeepsTheGlobalOne(t *testing.T) {
	files := map[string]string{globalPolicy: "level docker-prune allow\n", projectPolicy: "garbage\n"}
	if got := decision(runHook(payload("Bash", pruneCmd), polOpts(files))); got != "allow" {
		t.Errorf("an invalid project file must be skipped alone: %s", got)
	}
}

func TestRunExtraProtectedPaths(t *testing.T) {
	files := map[string]string{
		globalPolicy:  "protect ~/.kube\nprotect *.pem\n",
		projectPolicy: "protect secrets\nprotect config/*.key\n",
	}
	for _, c := range []string{"cat ~/.kube/config", "cat /home/u/.kube/config", "cat certs/server.pem", "cat secrets/db.txt",
		"cat ./secrets", "head config/a.key", "grep x /work/proj/secrets/a"} {
		if got := decision(runHook(payload("Bash", c), polOpts(files))); got != "deny" {
			t.Errorf("%q: %s, want deny", c, got)
		}
	}
	for _, c := range []string{"cat README.md", "cat config/a.txt", "cat /home/u/.kubernetes/x", "ls secrets"} {
		if got := decision(runHook(payload("Bash", c), polOpts(files))); got != "allow" {
			t.Errorf("%q: %s, want allow", c, got)
		}
	}
	if got := decision(runHook(payload("Bash", "cat ~/.kube/config"), polOpts(nil))); got != "allow" {
		t.Errorf("without a policy the path is not protected: %s", got)
	}
}

func TestRunProtectedPathUsesTheSecretReadLevel(t *testing.T) {
	files := map[string]string{globalPolicy: "protect ~/.kube\nlevel secret-read ask\n"}
	if got := decision(runHook(payload("Bash", "cat ~/.kube/config"), polOpts(files))); got != "ask" {
		t.Errorf("got %s, want ask", got)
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
	o.Exists = func(p string) bool { t.Fatalf("stat %s on the no-op path", p); return false }
	for _, c := range []string{"ls", "go test ./...", "git status && rm -rf ./dist", "echo hi | wc -l"} {
		if got := runHook(payload("Bash", c), o); got != "" {
			t.Errorf("%q produced %q", c, got)
		}
	}
}

func TestParsePolicyErrors(t *testing.T) {
	for _, bad := range []string{"nope\n", "level x ask\n", "level rm-outside-roots sometimes\n", "protect\n", "protect [\n", "protect a/b\n", "allow ls\n"} {
		if _, err := ParsePolicy(bad, "/home/u", ""); !errors.Is(err, ErrPolicy) {
			t.Errorf("%q: err = %v, want ErrPolicy", bad, err)
		}
	}
	p, err := ParsePolicy("protect ~/.kube\nprotect a/b\n", "/home/u", "/work/proj")
	if err != nil || len(p.Paths) != 2 || p.Paths[0] != "/home/u/.kube" || p.Paths[1] != "/work/proj/a/b" {
		t.Errorf("paths = %v, err = %v", p.Paths, err)
	}
}

// A realistic policy keeps the hook inside its 10 ms budget. In process, so
// the number is the hook's own work (files, stats, rules), not process
// start-up, which `aval bench` measures.
func TestRunWithARealisticPolicyStaysUnderTheGuardBudget(t *testing.T) {
	root := t.TempDir()
	priv := filepath.Join(root, "priv")
	repo := filepath.Join(root, "repo")
	var gp, pp strings.Builder
	for i := 0; i < 50; i++ {
		gp.WriteString("protect ~/vault" + string(rune('a'+i%26)) + "/*.key\n")
		pp.WriteString("protect secrets" + string(rune('a'+i%26)) + "\n")
	}
	gp.WriteString("level docker-prune ask\nlevel kubectl-delete ask\n")
	for p, s := range map[string]string{
		filepath.Join(priv, "guard.policy"):          gp.String(),
		filepath.Join(repo, ".aval", "guard.policy"): pp.String(),
		filepath.Join(repo, ".git", "HEAD"):          "ref: refs/heads/main\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	o := RunOptions{
		Home: root,
		Getenv: func(k string) string {
			if k == "AVAL_PRIVATE_DIR" {
				return priv
			}
			return ""
		},
		ReadFile: os.ReadFile,
		Exists:   func(p string) bool { _, err := os.Stat(p); return err == nil },
	}
	deep := filepath.ToSlash(filepath.Join(repo, "a", "b", "c"))
	in := func(c string) string {
		return `{"cwd":` + quote(deep) + `,"tool_name":"Bash","tool_input":{"command":` + quote(c) + `}}`
	}
	var times []time.Duration
	for i := 0; i < 200; i++ {
		for _, c := range []string{"cat ~/.kube/config", "cat secretsa/x", pruneCmd, "cat README.md", "rm -rf /opt/x", "cat vaulta/a.key"} {
			start := time.Now()
			runHook(in(c), o)
			times = append(times, time.Since(start))
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	if p95 := times[len(times)*95/100]; p95 > policyBudget {
		t.Errorf("p95 = %s, budget %s", p95, policyBudget)
	}
	if got := decision(runHook(in(pruneCmd), o)); got != "ask" {
		t.Errorf("the policy was not applied: %s", got)
	}
}
