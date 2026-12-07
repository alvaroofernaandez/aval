//go:build unix

package api_test

import (
	"errors"
	"os"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// listen starts a server in a fresh dir and returns its socket. The socket
// path is relative to that dir: macOS caps a socket path at 104 bytes, and
// t.TempDir() can be longer.
func listen(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	o := api.Options{StateDir: "state", Socket: "core.sock"}
	s, err := api.Listen(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return o.Socket
}

func TestTheSocketIsPrivate(t *testing.T) {
	sock := listen(t)
	fi, err := os.Stat(sock)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("socket mode %v, want 0600", fi.Mode().Perm())
	}
}

func TestASecondServerOnTheSameStateDirIsRefused(t *testing.T) {
	listen(t)
	_, err := api.Listen(api.Options{StateDir: "state", Socket: "core.sock"})
	var re *api.RunningError
	if !errors.Is(err, api.ErrRunning) || !errors.As(err, &re) || re.Dir != "state" {
		t.Fatalf("second Listen: %v, want a RunningError for state", err)
	}
	if fi, err := os.Stat("core.sock"); err != nil || fi.Mode()&os.ModeSocket == 0 {
		t.Errorf("the refused server touched the running one's socket: %v", err)
	}
}

func TestAStaleSocketFileIsReplaced(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("core.sock", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := api.Listen(api.Options{StateDir: "state", Socket: "core.sock"})
	if err != nil {
		t.Fatalf("Listen over a stale socket file: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestTheLockIsReleasedOnClose(t *testing.T) {
	t.Chdir(t.TempDir())
	o := api.Options{StateDir: "state", Socket: "core.sock"}
	for i := range 2 {
		s, err := api.Listen(o)
		if err != nil {
			t.Fatalf("start %d: %v", i+1, err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSocketPathPrefersTheRuntimeDir(t *testing.T) {
	for _, c := range []struct{ run, want string }{
		{"/run/user/501", "/run/user/501/aval/core.sock"},
		{"", "/state/core.sock"},
		{"relative", "/state/core.sock"},
	} {
		env := func(string) string { return c.run }
		if got := api.SocketPath(env, "/state"); got != c.want {
			t.Errorf("XDG_RUNTIME_DIR=%q: %q, want %q", c.run, got, c.want)
		}
	}
}
