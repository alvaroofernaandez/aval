//go:build unix

package api_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"sync"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

// start runs a server in a fresh dir and returns its socket. The socket path
// is relative to that dir: macOS caps a socket path at 104 bytes, and
// t.TempDir() can be longer.
func start(t testing.TB, o api.Options) string {
	t.Helper()
	t.Chdir(t.TempDir())
	serve(t, o)
	return "core.sock"
}

// serve runs a server on core.sock in the current dir until the test ends or
// stop is called.
func serve(t testing.TB, o api.Options) (stop func()) {
	t.Helper()
	if o.StateDir == "" {
		o.StateDir = "state"
	}
	o.Socket = "core.sock"
	s, err := api.Listen(o)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve() }()
	var once sync.Once
	stop = func() {
		once.Do(func() {
			if err := errors.Join(s.Close(), <-done); err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(stop)
	return stop
}

func dial(t testing.TB, sock string) *client.Conn {
	t.Helper()
	c, err := client.Dial(sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func TestTheSocketIsPrivate(t *testing.T) {
	sock := start(t, api.Options{})
	fi, err := os.Stat(sock)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("socket mode %v, want 0600", fi.Mode().Perm())
	}
}

func TestASecondServerOnTheSameStateDirIsRefused(t *testing.T) {
	start(t, api.Options{})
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

func TestLsOnAFreshCoreIsAnEmptyList(t *testing.T) {
	c := dial(t, start(t, api.Options{}))
	var got json.RawMessage
	if err := c.Call("ls", nil, &got); err != nil {
		t.Fatalf("ls: %v", err)
	}
	if string(got) != "[]" {
		t.Errorf("ls = %s, want []", got)
	}
}

// raw sends one line and reads the answer, as a client of another build would.
func raw(t *testing.T, sock string, lines ...string) api.Response {
	t.Helper()
	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := bufio.NewScanner(c)
	var resp api.Response
	for _, l := range lines {
		if _, err := c.Write([]byte(l + "\n")); err != nil {
			t.Fatal(err)
		}
		if !r.Scan() {
			t.Fatalf("no answer to %s: %v", l, r.Err())
		}
		if err := json.Unmarshal(r.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
	}
	return resp
}

func TestTheHandshakeChecksTheVersion(t *testing.T) {
	sock := start(t, api.Options{})
	for _, c := range []struct {
		name, line string
		want       error
	}{
		{"another version", `{"id":1,"method":"hello","params":{"version":2}}`, api.ErrVersion},
		{"no hello first", `{"id":1,"method":"ls"}`, api.ErrHandshake},
		{"not json", `hello`, api.ErrBadRequest},
	} {
		if resp := raw(t, sock, c.line); !errors.Is(resp.Error, c.want) {
			t.Errorf("%s: %v, want %v", c.name, resp.Error, c.want)
		}
	}
	if resp := raw(t, sock, `{"id":1,"method":"hello","params":{"version":1}}`, `{"id":2,"method":"nope"}`); !errors.Is(resp.Error, api.ErrBadRequest) || resp.ID != 2 {
		t.Errorf("unknown method: %+v, want bad_request for id 2", resp)
	}
}

func TestAnotherUserIsRefused(t *testing.T) {
	sock := start(t, api.WithPeerUID(api.Options{}, os.Getuid()+1))
	if _, err := client.Dial(sock); !errors.Is(err, api.ErrPeer) {
		t.Fatalf("dial as another user: %v, want ErrPeer", err)
	}
}
