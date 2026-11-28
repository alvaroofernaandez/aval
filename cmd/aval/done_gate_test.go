package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// goProject is a git repo with a Go module whose one test fails once b.go exists.
func goProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(name string, args ...string) {
		t.Helper()
		c := exec.Command(name, args...)
		c.Dir = dir
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
	}
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/p\n\ngo 1.21\n")
	writeFile(t, filepath.Join(dir, "a.go"), "package p\n")
	run("git", "init", "-q")
	run("git", "add", ".")
	run("git", "commit", "-q", "-m", "init")
	return dir
}

func doneGateEnv(cache string, extra map[string]string) func(string) string {
	return func(k string) string {
		if v, ok := extra[k]; ok {
			return v
		}
		if k == "XDG_CACHE_HOME" {
			return cache
		}
		return os.Getenv(k)
	}
}

func runDoneGate(t *testing.T, args []string, in string, env func(string) string) string {
	t.Helper()
	var out bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(in), stdout: &out, stderr: &bytes.Buffer{}, env: env}
	if err := runHook(append([]string{"done-gate"}, args...), c); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestDoneGateBlocksOnceOnAFailingTestThenLetsGo(t *testing.T) {
	dir, cache := goProject(t), t.TempDir()
	env := doneGateEnv(cache, nil)
	payload := func(active bool) string {
		b, _ := json.Marshal(map[string]any{"session_id": "s", "cwd": dir, "stop_hook_active": active})
		return string(b)
	}
	runDoneGate(t, []string{"mark"}, payload(false), env)
	writeFile(t, filepath.Join(dir, "a_test.go"), "package p\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) { t.Fatal(\"nope\") }\n")

	out := runDoneGate(t, nil, payload(false), env)
	var v struct{ Decision, Reason string }
	if err := json.Unmarshal([]byte(out), &v); err != nil || v.Decision != "block" || !strings.Contains(v.Reason, "TestBroken") {
		t.Fatalf("want a block naming TestBroken, got %q", out)
	}
	if again := runDoneGate(t, nil, payload(true), env); again != "" {
		t.Fatalf("stop_hook_active must let the stop go, got %q", again)
	}
}

func TestDoneGateIgnoresDocsAndIsOffUnderStandard(t *testing.T) {
	dir, cache := goProject(t), t.TempDir()
	in := `{"session_id":"s","cwd":` + q(dir) + `}`
	writeFile(t, filepath.Join(dir, "README.md"), "x")
	if out := runDoneGate(t, nil, in, doneGateEnv(cache, nil)); out != "" {
		t.Fatalf("docs only: %q", out)
	}
	writeFile(t, filepath.Join(dir, "a_test.go"), "package p\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) { t.Fatal(\"nope\") }\n")
	if out := runDoneGate(t, nil, in, doneGateEnv(cache, map[string]string{"AVAL_HOOK_PROFILE": "standard"})); out != "" {
		t.Fatalf("done-gate is a strict-only hook, got %q", out)
	}
}
