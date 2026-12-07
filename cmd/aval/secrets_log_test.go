package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

// logRig is a rig whose exec logs to a private file in a temp dir, from a
// Claude Code session.
func logRig(t *testing.T) *secretsRig {
	r := newRig()
	r.log = filepath.Join(t.TempDir(), "private", "secrets.log")
	r.env = map[string]string{"CLAUDE_CODE_SESSION_ID": "sess-1"}
	r.tty = true
	_ = r.store.Set("A", sentinel)
	_ = r.store.Set("X", sentinel+"-x")
	return r
}

func TestSecretsExecLogsNamesNeverValues(t *testing.T) {
	r := logRig(t)
	if err := r.run("", "exec", "A", "--", "echo", "{{secret:X}}"); err != nil || !r.execCalled {
		t.Fatalf("exec: %v, called %v", err, r.execCalled)
	}
	raw, err := os.ReadFile(r.log)
	if err != nil {
		t.Fatalf("exec left no usage log: %v", err)
	}
	if strings.Contains(string(raw), sentinel) {
		t.Error("the usage log holds a secret value")
	}
	us, _ := secrets.ReadUses(r.log, 50)
	if len(us) != 1 || !slices.Equal(us[0].Names, []string{"A", "X"}) || us[0].Session != "sess-1" || us[0].Command != "echo" || us[0].Time.IsZero() {
		t.Errorf("logged %+v, want one entry: A, X in sess-1 by echo", us)
	}
}

func TestSecretsLogListsTheNewestRuns(t *testing.T) {
	r := logRig(t)
	for _, n := range []string{"A", "X"} {
		if err := r.run("", "exec", n, "--", "echo"); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.run("", "log", "--limit", "1"); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(r.out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[1], "sess-1") || !strings.HasSuffix(lines[1], " X") {
		t.Errorf("log --limit 1 = %q, want a header and the X run", r.out.String())
	}
	var u *usageError
	if err := r.run("", "log", "--limit", "x"); !errors.As(err, &u) {
		t.Errorf("log --limit x: err = %v, want a usage error", err)
	}
}

// A log that cannot be written is said once on stderr; the command still runs.
func TestSecretsExecRunsWhenTheLogFails(t *testing.T) {
	r := logRig(t)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r.log = filepath.Join(blocker, "secrets.log")
	if err := r.run("", "exec", "A", "--", "echo"); err != nil || !r.execCalled {
		t.Fatalf("exec: %v, called %v; want it to run", err, r.execCalled)
	}
	if got := strings.Count(r.errb.String(), "\n"); got != 1 || strings.Contains(r.errb.String(), sentinel) {
		t.Errorf("stderr = %q, want one line with no value", r.errb.String())
	}
}
