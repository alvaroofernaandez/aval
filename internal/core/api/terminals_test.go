//go:build unix

package api_test

import (
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

// fakeTerm is a terminal with no process: the test drives its sink. Kill ends
// it with 137, as SIGKILL does.
type fakeTerm struct {
	sink api.Sink
	mu   sync.Mutex
	done bool
}

func (f *fakeTerm) Write(p []byte) (int, error) { return len(p), nil }

func (f *fakeTerm) Kill() error {
	f.exit(137)
	return nil
}

func (f *fakeTerm) exit(code int) {
	f.mu.Lock()
	done := f.done
	f.done = true
	f.mu.Unlock()
	if !done {
		f.sink.Exit(code)
	}
}

// fakes spawns fakeTerms, in order: the k-th one is terminal tk. A command
// named "missing" fails to start.
type fakes struct {
	mu    sync.Mutex
	terms []*fakeTerm
}

func (fs *fakes) spawn(cmd []string, _ string, sink api.Sink) (api.Terminal, error) {
	if cmd[0] == "missing" {
		return nil, errors.New("exec: not found")
	}
	f := &fakeTerm{sink: sink}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.terms = append(fs.terms, f)
	return f, nil
}

func (fs *fakes) term(i int) *fakeTerm {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return fs.terms[i]
}

func run(t *testing.T, c *client.Conn, cmd ...string) string {
	t.Helper()
	var r api.RunResult
	if err := c.Call("run", api.RunParams{Command: cmd, Cwd: "/w"}, &r); err != nil {
		t.Fatalf("run %v: %v", cmd, err)
	}
	return r.ID
}

func ls(t *testing.T, c *client.Conn) []api.TerminalInfo {
	t.Helper()
	var got []api.TerminalInfo
	if err := c.Call("ls", nil, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestRunListsTheTerminalAlive(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	if id := run(t, c, "go", "test"); id != "t1" {
		t.Errorf("run id %q, want t1", id)
	}
	want := []api.TerminalInfo{{ID: "t1", Command: []string{"go", "test"}, Cwd: "/w", State: "alive"}}
	if got := ls(t, c); !reflect.DeepEqual(got, want) {
		t.Errorf("ls = %+v, want %+v", got, want)
	}
}

func TestACommandThatCannotStartIsRefused(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	if err := c.Call("run", api.RunParams{Command: []string{"missing"}}, nil); !errors.Is(err, api.ErrSpawn) {
		t.Fatalf("run missing: %v, want ErrSpawn", err)
	}
	if err := c.Call("run", api.RunParams{}, nil); !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("run with no command: %v, want ErrBadRequest", err)
	}
	if err := dial(t, start(t, api.Options{})).Call("run", api.RunParams{Command: []string{"sh"}}, nil); !errors.Is(err, api.ErrSpawn) {
		t.Errorf("run on a core with no spawner: %v, want ErrSpawn", err)
	}
	if got := ls(t, c); len(got) != 1 || got[0].State != "exited" || got[0].ExitCode != 127 {
		t.Errorf("ls = %+v, want t1 exited with 127", got)
	}
}

func TestTerminalsComeBackExitedAfterARestart(t *testing.T) {
	var fs fakes
	t.Chdir(t.TempDir())
	stop := serve(t, api.Options{Spawn: fs.spawn})
	c := dial(t, "core.sock")
	run(t, c, "make")
	fs.term(0).exit(2)
	run(t, c, "sleep")
	stop()

	serve(t, api.Options{Spawn: fs.spawn})
	c = dial(t, "core.sock")
	got := ls(t, c)
	if len(got) != 2 || got[0].State != "exited" || got[0].ExitCode != 2 || got[1].State != "exited" {
		t.Errorf("after restart: %+v, want t1 exited with 2 and t2 exited", got)
	}
	if id := run(t, c, "make"); id != "t3" {
		t.Errorf("first id after restart %q, want t3", id)
	}
}
