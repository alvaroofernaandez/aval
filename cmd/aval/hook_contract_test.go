package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testdata/hook-contract-v1 pins the payloads an agent sends to `aval hook
// guard` today (docs/contract.md, "Hooks"): the fields Claude Code sends,
// including one aval does not know. Never edit a fixture to make a test pass:
// a failure means a payload an agent already sends is no longer understood.
func TestHookContractV1Guard(t *testing.T) {
	cases := []struct {
		fixture string
		deny    bool
	}{
		{"guard-deny", true},
		{"guard-allow", false},
		{"guard-other-tool", false}, // not Bash: no opinion
		{"guard-bad-json", false},   // fails open
	}
	for _, c := range cases {
		t.Run(c.fixture, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", "hook-contract-v1", c.fixture+".in.json"))
			if err != nil {
				t.Fatal(err)
			}
			cwd, _ := json.Marshal(t.TempDir())
			in := strings.ReplaceAll(string(raw), "@CWD@", strings.Trim(string(cwd), `"`))
			env := map[string]string{"HOME": t.TempDir(), "AVAL_PRIVATE_DIR": t.TempDir()}
			var out, errb bytes.Buffer
			code := run([]string{"hook", "guard"}, strings.NewReader(in), &out, &errb, func(k string) string { return env[k] })
			if code != 0 {
				t.Fatalf("exit %d, want 0: a hook never fails the agent (stderr %q)", code, errb.String())
			}
			if !c.deny {
				if out.Len() != 0 {
					t.Errorf("stdout = %q, want none", out.String())
				}
				return
			}
			var got struct {
				Out struct {
					Event    string `json:"hookEventName"`
					Decision string `json:"permissionDecision"`
					Reason   string `json:"permissionDecisionReason"`
				} `json:"hookSpecificOutput"`
			}
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("stdout %q is not the decision JSON: %v", out.String(), err)
			}
			if got.Out.Event != "PreToolUse" || got.Out.Decision != "deny" || got.Out.Reason == "" {
				t.Errorf("decision = %+v, want a PreToolUse deny with a reason", got.Out)
			}
		})
	}
}

// The profile contract: AVAL_HOOK_PROFILE=minimal turns a hook off with exit 0,
// nothing on stdout and one line on stderr; guard is never turned off.
func TestHookContractV1ProfileExitSemantics(t *testing.T) {
	for _, tc := range []struct {
		hook, profile string
		off           bool
	}{
		{"fmt", "minimal", true},
		{"done-gate", "standard", true},
		{"done-gate", "strict", false},
		{"guard", "minimal", false},
	} {
		env := map[string]string{"HOME": t.TempDir(), "AVAL_PRIVATE_DIR": t.TempDir(), "AVAL_HOOK_PROFILE": tc.profile}
		var out, errb bytes.Buffer
		code := run([]string{"hook", tc.hook}, strings.NewReader(`{}`), &out, &errb, func(k string) string { return env[k] })
		isOff := strings.Contains(errb.String(), "off under AVAL_HOOK_PROFILE="+tc.profile)
		if code != 0 || out.Len() != 0 && tc.off || isOff != tc.off {
			t.Errorf("%s under %s: exit %d, stdout %q, stderr %q, want exit 0 and off=%v", tc.hook, tc.profile, code, out.String(), errb.String(), tc.off)
		}
	}
}
