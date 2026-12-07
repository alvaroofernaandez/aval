//go:build unix

package main

import (
	"strings"
	"testing"
)

func TestCtlRunWithAParentAndWorkspaceAndKillChildren(t *testing.T) {
	ctl := startCore(t)
	if r := ctl("run", "--bg", "--workspace", "task-a", "sleep", "60"); r.code != 0 || r.stdout != "t1\n" {
		t.Fatalf("run parent: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if r := ctl("run", "--bg", "--parent", "t1", "--workspace", "task-a", "sleep", "60"); r.code != 0 || r.stdout != "t2\n" {
		t.Fatalf("run child: exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if r := ctl("ls", "--json"); !strings.Contains(r.stdout, `"parent": "t1"`) || !strings.Contains(r.stdout, `"workspace": "task-a"`) {
		t.Errorf("ls --json lacks the parent and workspace:\n%s", r.stdout)
	}
	if r := ctl("kill", "t1"); r.code != 1 || !strings.Contains(r.stderr, "t2") {
		t.Errorf("kill of a parent: exit %d, stderr %q; want 1 listing t2", r.code, r.stderr)
	}
	if r := ctl("kill", "--children", "t1"); r.code != 0 {
		t.Errorf("kill --children: exit %d, stderr %q", r.code, r.stderr)
	}
	if r := ctl("wait", "t2"); r.code != 137 {
		t.Errorf("wait t2: exit %d, want 137: the child was stopped too", r.code)
	}
}
