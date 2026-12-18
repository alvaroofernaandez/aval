//go:build unix

package api_test

import (
	"errors"
	"net"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
	"github.com/alvaroofernaandez/aval/internal/core/model"
)

// fakeTerm is a terminal with no process: the test drives its sink and reads
// what was typed into it. Kill ends it with 137, as SIGKILL does.
type fakeTerm struct {
	sink api.Sink
	mu   sync.Mutex
	in   []byte
	size api.Size
	env  []string
	done bool
}

func (f *fakeTerm) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.in = append(f.in, p...)
	return len(p), nil
}

func (f *fakeTerm) Kill() error {
	f.exit(137)
	return nil
}

func (f *fakeTerm) Resize(rows, cols uint16) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.size = api.Size{Rows: rows, Cols: cols}
	return nil
}

// sized is the size the terminal started at or was last resized to.
func (f *fakeTerm) sized() api.Size {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.size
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

func (f *fakeTerm) typed() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return string(f.in)
}

// fakes spawns fakeTerms, in order: the k-th one is terminal tk. A command
// named "missing" fails to start.
type fakes struct {
	mu    sync.Mutex
	terms []*fakeTerm
}

func (fs *fakes) spawn(cmd []string, _ string, size api.Size, env []string, sink api.Sink) (api.Terminal, error) {
	if cmd[0] == "missing" {
		return nil, errors.New("exec: not found")
	}
	f := &fakeTerm{sink: sink, size: size, env: env}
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
	want := []api.TerminalInfo{{ID: "t1", Command: []string{"go", "test"}, Cwd: "/w", State: "alive", Workspace: "bg"}}
	if got := ls(t, c); !reflect.DeepEqual(got, want) {
		t.Errorf("ls = %+v, want %+v", got, want)
	}
}

func TestWaitReturnsTheExitCodeAndTheTail(t *testing.T) {
	var fs fakes
	sock := start(t, api.Options{Spawn: fs.spawn})
	c := dial(t, sock)
	id := run(t, c, "go", "test")
	waiter := dial(t, sock)
	got := make(chan api.WaitResult, 1)
	go func() {
		var r api.WaitResult
		if err := waiter.Call("wait", api.WaitParams{ID: id}, &r); err != nil {
			t.Error(err)
		}
		got <- r
	}()
	fs.term(0).sink.Output([]byte("ok\n"))
	fs.term(0).exit(3)
	r := <-got
	if r.State != "exited" || r.ExitCode != 3 || string(r.Tail) != "ok\n" {
		t.Errorf("wait = %+v, want exited with 3 and tail ok", r)
	}
}

func TestWaitTimesOut(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	id := run(t, c, "sleep")
	if err := c.Call("wait", api.WaitParams{ID: id, TimeoutMS: 1}, nil); !errors.Is(err, api.ErrTimeout) {
		t.Fatalf("wait: %v, want ErrTimeout", err)
	}
}

func TestSendTypesIntoTheTerminal(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	id := run(t, c, "sh")
	if err := c.Call("send", api.SendParams{ID: id, Data: []byte("y\n")}, nil); err != nil {
		t.Fatal(err)
	}
	if got := fs.term(0).typed(); got != "y\n" {
		t.Errorf("typed %q, want y and a newline", got)
	}
	fs.term(0).exit(0)
	if err := c.Call("send", api.SendParams{ID: id, Data: []byte("y\n")}, nil); !errors.Is(err, api.ErrNotRunning) {
		t.Errorf("send to an exited terminal: %v, want ErrNotRunning", err)
	}
}

func TestUnknownTerminalsAreNotFound(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	for _, m := range []string{"send", "wait", "kill"} {
		if err := c.Call(m, api.SendParams{ID: "t9"}, nil); !errors.Is(err, api.ErrNotFound) {
			t.Errorf("%s t9: %v, want ErrNotFound", m, err)
		}
	}
}

func TestKillEndsTheTerminal(t *testing.T) {
	var fs fakes
	c := dial(t, start(t, api.Options{Spawn: fs.spawn}))
	id := run(t, c, "sleep")
	if err := c.Call("kill", api.KillParams{ID: id}, nil); err != nil {
		t.Fatal(err)
	}
	if got := ls(t, c); got[0].State != "exited" || got[0].ExitCode != 137 {
		t.Errorf("after kill: %+v, want exited with 137", got[0])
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

func TestAWaiterThatHangsUpIsReleased(t *testing.T) {
	var fs fakes
	closed := make(chan struct{}, 4)
	sock := start(t, api.WithConnClosed(api.Options{Spawn: fs.spawn}, func() { closed <- struct{}{} }))
	run(t, dial(t, sock), "sleep")
	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{`{"id":1,"method":"hello","params":{"version":1}}`, `{"id":2,"method":"wait","params":{"id":"t1"}}`} {
		if _, err := c.Write([]byte(l + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	c.Close()
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Error("a waiter that hung up still holds its connection while t1 runs")
	}
	if got := ls(t, dial(t, sock)); got[0].State != "alive" {
		t.Errorf("t1 %s, want alive: the hang-up must not touch the terminal", got[0].State)
	}
}

func TestTerminalExitFollowsTheLastOutputAndTheStateEvent(t *testing.T) {
	var fs fakes
	sock := start(t, api.Options{Spawn: fs.spawn})
	all, only2 := dial(t, sock), dial(t, sock)
	if err := all.Subscribe(); err != nil {
		t.Fatal(err)
	}
	if err := only2.Subscribe("t2"); err != nil {
		t.Fatal(err)
	}
	c := dial(t, sock)
	run(t, c, "ok")
	run(t, c, "fail")
	fs.term(0).sink.Output([]byte("bye"))
	fs.term(0).exit(0)
	fs.term(1).sink.Output([]byte("oops"))
	fs.term(1).exit(3)

	type seen struct {
		event, terminal, state string
		code                   int
	}
	collect := func(c *client.Conn, exits int) []seen {
		var out []seen
		stop := time.AfterFunc(5*time.Second, func() { c.Close() }) // a missing terminal.exit must fail, not hang
		defer stop.Stop()
		for exits > 0 {
			e, err := c.Next()
			if err != nil {
				t.Fatalf("waiting for terminal.exit after %+v: %v", out, err)
			}
			s := seen{event: e.Event, terminal: e.Terminal, code: -1}
			switch {
			case e.Event == api.EvExit:
				exits--
				if e.ExitCode == nil {
					t.Fatalf("terminal.exit without exit_code: %+v", e)
				}
				s.code = *e.ExitCode
			case e.Event == api.EvModel && e.Change.Op == model.OpState && e.Change.State == model.Exited:
				s.terminal, s.state = string(e.Change.Pane), string(e.Change.State)
			case e.Event == api.EvOutput:
			default:
				continue
			}
			out = append(out, s)
		}
		return out
	}
	want := []seen{
		{"terminal.output", "t1", "", -1},
		{"model.changed", "t1.pane", "exited", -1},
		{"terminal.exit", "t1", "", 0},
		{"terminal.output", "t2", "", -1},
		{"model.changed", "t2.pane", "exited", -1},
		{"terminal.exit", "t2", "", 3},
	}
	if got := collect(all, 2); !reflect.DeepEqual(got, want) {
		t.Errorf("unfiltered subscriber:\n got %+v\nwant %+v", got, want)
	}
	got := collect(only2, 1)
	for _, s := range got {
		if s.event == api.EvExit && s.terminal != "t2" {
			t.Errorf("subscriber of t2 got %+v", s)
		}
	}
	if n := len(got); n == 0 || got[n-1] != want[5] {
		t.Errorf("subscriber of t2 saw %+v, want it to end with %+v", got, want[5])
	}
}
