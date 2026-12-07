package tests

import (
	"strings"
	"testing"
	"time"
)

// TestJobEndToEnd drives the real binary: a job started by one aval process is
// finished by its detached supervisor, long after that process exited, and its
// output is read once per chain.
func TestJobEndToEnd(t *testing.T) {
	aval := avalBin(t)
	home, state := t.TempDir(), t.TempDir()
	env := isoEnv(home, "AVAL_NO_UPDATE_CHECK=1", "XDG_STATE_HOME="+state)
	cwd := t.TempDir()

	want := run(cwd, env, "", aval, "version")
	eq(t, "version exit", 0, want.Code)

	started := run(cwd, env, "", aval, "job", "run", "--", aval, "version")
	eq(t, "job run exit\n"+started.Out(), 0, started.Code)
	id := strings.TrimSpace(started.Stdout)

	done := eventually(20*time.Second, func() bool {
		return strings.Contains(run(cwd, env, "", aval, "job", "status", id, "--json").Stdout, `"state": "finished"`)
	})
	if !done {
		t.Fatalf("job %s never finished: %s", id, run(cwd, env, "", aval, "job", "status", id, "--json").Out())
	}

	tail := run(cwd, env, "", aval, "job", "tail", id)
	eq(t, "tail output", want.Stdout, tail.Stdout)
	if again := run(cwd, env, "", aval, "job", "tail", id); again.Stdout != "" {
		t.Errorf("a second tail replayed %q", again.Stdout)
	}
	if list := run(cwd, env, "", aval, "job", "list"); !strings.Contains(list.Stdout, id) {
		t.Errorf("job list lacks %s:\n%s", id, list.Out())
	}
	if bad := run(cwd, env, "", aval, "job", "status", "nope"); bad.Code == 0 {
		t.Errorf("status of a bad id exited 0")
	}
}
