//go:build unix

package main

import (
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// TestCtlRunRestartSurvivesACoreRestart runs a real process, stops the core
// and starts another on the same state dir: the terminal has the same id and
// a new process that answers a send, while a terminal without --restart is exited.
func TestCtlRunRestartSurvivesACoreRestart(t *testing.T) {
	t.Chdir(t.TempDir())
	listen := func() *api.Server {
		s, err := api.Listen(api.Options{StateDir: "state", Socket: "core.sock", Spawn: api.Exec})
		if err != nil {
			t.Fatal(err)
		}
		go s.Serve()
		return s
	}
	env := map[string]string{"HOME": t.TempDir(), "AVAL_LANG": "en"}
	ctl := func(args ...string) invocation {
		return runIn(t, env, "", append([]string{"ctl", "--socket", "core.sock"}, args...)...)
	}
	s := listen()
	for i, args := range [][]string{
		{"run", "--bg", "--restart", "sh", "-c", "read l; echo got $l; exit 3"},
		{"run", "--bg", "sleep", "60"},
	} {
		if r := ctl(args...); r.code != 0 {
			t.Fatalf("run %d: exit %d, stderr %q", i, r.code, r.stderr)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s = listen()
	t.Cleanup(func() { s.Close() })
	r := ctl("ls", "--json")
	if strings.Count(r.stdout, `"state": "alive"`) != 1 || strings.Count(r.stdout, `"state": "exited"`) != 1 {
		t.Fatalf("ls after the restart:\n%s\nwant t1 alive and t2 exited", r.stdout)
	}
	if r := ctl("send", "t1", "hi"); r.code != 0 {
		t.Fatalf("send to the restarted t1: exit %d, stderr %q", r.code, r.stderr)
	}
	if r := ctl("wait", "t1"); r.code != 3 || r.stdout != "got hi\n" {
		t.Errorf("wait t1: exit %d, stdout %q; want 3 and the new process's output", r.code, r.stdout)
	}
}
