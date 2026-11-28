package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func profileEnv(profile string) func(string) string {
	return func(k string) string {
		if k == "AVAL_HOOK_PROFILE" {
			return profile
		}
		return os.Getenv(k)
	}
}

func TestRunHookOffUnderTheProfileSaysSoAndDoesNothing(t *testing.T) {
	cache, proj := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("DESIGN_PIPELINE_OFF", "")
	in := `{"session_id":"s","cwd":` + q(proj) + `,"tool_name":"Edit","tool_input":{"file_path":` + q(filepath.Join(proj, "Button.tsx")) + `}}`
	var out, errb bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(in), stdout: &out, stderr: &errb, env: profileEnv("minimal")}
	if err := runHook([]string{"design-gate"}, c); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Errorf("an off hook must print nothing on stdout, got %q", out.String())
	}
	if want := "aval hook design-gate: off under AVAL_HOOK_PROFILE=minimal\n"; errb.String() != want {
		t.Errorf("stderr = %q, want %q", errb.String(), want)
	}
}

func TestRunHookStillRunsUnderTheProfile(t *testing.T) {
	cache, proj := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("DESIGN_PIPELINE_OFF", "")
	in := `{"session_id":"s","cwd":` + q(proj) + `,"tool_name":"Edit","tool_input":{"file_path":` + q(filepath.Join(proj, "Button.tsx")) + `}}`
	var out, errb bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(in), stdout: &out, stderr: &errb, env: profileEnv("standard")}
	if err := runHook([]string{"design-gate"}, c); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"permissionDecision":"deny"`) || errb.Len() != 0 {
		t.Errorf("design-gate must run under standard: out=%q err=%q", out.String(), errb.String())
	}
}

func TestRunHookGuardRunsUnderMinimal(t *testing.T) {
	in := `{"tool_name":"Bash","tool_input":{"command":"rm -rf /"},"cwd":` + q(t.TempDir()) + `}`
	var out, errb bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(in), stdout: &out, stderr: &errb, env: profileEnv("minimal")}
	if err := runHook([]string{"guard"}, c); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "deny") || strings.Contains(errb.String(), "off under") {
		t.Errorf("guard must stay on: out=%q err=%q", out.String(), errb.String())
	}
}

func TestRunHookUnknownProfileWarnsAndRunsStrict(t *testing.T) {
	var out, errb bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(`{}`), stdout: &out, stderr: &errb, env: profileEnv("paranoid")}
	if err := runHook([]string{"fmt"}, c); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(errb.String(), "AVAL_HOOK_PROFILE=paranoid") {
		t.Errorf("want a warning naming the value, got %q", errb.String())
	}
}

func TestRunDoctorShowsTheHookProfile(t *testing.T) {
	repo, home := fakeMachine(t)
	t.Setenv("AVAL_HOOK_PROFILE", "minimal")
	var out bytes.Buffer
	_ = runDoctor(repo, home, []string{"--json"}, &out, uiSettings{})
	var rs []struct{ ID, Status, Message string }
	if err := json.Unmarshal(out.Bytes(), &rs); err != nil {
		t.Fatal(err)
	}
	for _, r := range rs {
		if r.ID == "hook-profile" {
			if r.Status != "warn" || !strings.Contains(r.Message, "done-gate") {
				t.Errorf("hook-profile = %+v", r)
			}
			return
		}
	}
	t.Fatalf("no hook-profile check in %s", out.String())
}

func TestSessionStartSaysWhenTheProfileDegrades(t *testing.T) {
	var out bytes.Buffer
	c := cmdIO{stdin: strings.NewReader(`{"cwd":` + q(t.TempDir()) + `}`), stdout: &out, stderr: io.Discard, env: profileEnv("standard")}
	if err := runHook([]string{"repo-profile"}, c); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "AVAL_HOOK_PROFILE=standard") || !strings.Contains(out.String(), "done-gate") {
		t.Errorf("session start must name the profile and what is off: %q", out.String())
	}
	out.Reset()
	c.stdin, c.env = strings.NewReader(`{"cwd":`+q(t.TempDir())+`}`), profileEnv("")
	_ = runHook([]string{"repo-profile"}, c)
	if strings.Contains(out.String(), "AVAL_HOOK_PROFILE") {
		t.Errorf("strict must add no notice: %q", out.String())
	}
}
