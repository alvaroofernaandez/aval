//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

// startCore serves a core on core.sock in a fresh working directory (a
// relative path keeps the socket under the macOS 104-byte limit) and returns
// a ctl runner aimed at it.
func startCore(t *testing.T) func(args ...string) invocation {
	t.Helper()
	t.Chdir(t.TempDir())
	s, err := api.Listen(api.Options{StateDir: "state", Socket: "core.sock", Spawn: api.Exec})
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve()
	t.Cleanup(func() { s.Close() })
	env := map[string]string{"HOME": t.TempDir(), "AVAL_LANG": "en"}
	return func(args ...string) invocation {
		return runIn(t, env, "", append([]string{"ctl", "--socket", "core.sock"}, args...)...)
	}
}

func TestCtlExitCodes(t *testing.T) {
	ctl := startCore(t)
	steps := []struct {
		args []string
		code int
		out  string
	}{
		{[]string{"run", "--bg", "sh", "-c", "read l; echo got $l; exit 3"}, 0, "t1\n"},
		{[]string{"send", "t1", "hi"}, 0, ""},
		{[]string{"wait", "t1"}, 3, "got hi\n"},
		{[]string{"run", "--bg", "sleep", "60"}, 0, "t2\n"},
		{[]string{"wait", "--timeout", "50ms", "t2"}, 124, ""},
		{[]string{"kill", "t2"}, 0, ""},
		{[]string{"wait", "t2"}, 137, ""},
		{[]string{"send", "t2", "late"}, 1, ""},
		{[]string{"wait", "t9"}, 1, ""},
		{[]string{"run", "sh", "-c", "echo fg; exit 4"}, 4, "fg\n"},
		{[]string{}, 2, ""},
		{[]string{"frob"}, 2, ""},
		{[]string{"wait"}, 2, ""},
	}
	for _, s := range steps {
		r := ctl(s.args...)
		if r.code != s.code || r.stdout != s.out {
			t.Errorf("ctl %q: exit %d, stdout %q, stderr %q; want exit %d, stdout %q", s.args, r.code, r.stdout, r.stderr, s.code, s.out)
		}
	}
}

func TestCtlUIMCPServesTheToolOverStdio(t *testing.T) {
	startCore(t)
	env := map[string]string{"HOME": t.TempDir(), "AVAL_LANG": "en"}
	r := runIn(t, env, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`+"\n", "ctl", "--socket", "core.sock", "ui-mcp")
	if r.code != 0 || !strings.Contains(r.stdout, `"aval_ui"`) {
		t.Errorf("ctl ui-mcp: exit %d, stdout %q, stderr %q; want exit 0 listing aval_ui", r.code, r.stdout, r.stderr)
	}
}

func TestCtlWithNoCoreExits3(t *testing.T) {
	t.Chdir(t.TempDir())
	r := runIn(t, map[string]string{"HOME": t.TempDir(), "AVAL_LANG": "en"}, "", "ctl", "--socket", "none.sock", "ls")
	if r.code != 3 || !strings.Contains(r.stderr, "aval ctl serve") {
		t.Errorf("exit %d, stderr %q; want 3 and how to start the core", r.code, r.stderr)
	}
}

func TestCtlLsJSONGolden(t *testing.T) {
	golden, err := filepath.Abs(filepath.Join("testdata", "ctl-ls.json")) // before startCore moves
	if err != nil {
		t.Fatal(err)
	}
	ctl := startCore(t)
	c, err := client.Dial("core.sock")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, cmd := range [][]string{{"sh", "-c", "exit 2"}, {"sleep", "60"}} {
		if err := c.Call("run", api.RunParams{Command: cmd, Cwd: "/"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Call("wait", api.WaitParams{ID: "t1"}, nil); err != nil {
		t.Fatal(err)
	}
	r := ctl("ls", "--json")
	if r.code != 0 {
		t.Fatalf("ls --json: exit %d, stderr %q", r.code, r.stderr)
	}
	if *updateGolden {
		if err := os.WriteFile(golden, []byte(r.stdout), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if want, err := os.ReadFile(golden); err != nil || r.stdout != string(want) {
		t.Errorf("ls --json changed (go test ./cmd/aval -run TestCtlLsJSONGolden -update), %v:\n%s", err, r.stdout)
	}
	if r := ctl("ls"); !strings.Contains(r.stdout, "t2") || !strings.Contains(r.stdout, "alive") {
		t.Errorf("ls: %q", r.stdout)
	}
}
