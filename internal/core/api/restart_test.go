//go:build unix

package api_test

import (
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

// spawned records every Spawn call, in order.
type spawned struct {
	fakes
	calls [][]string
	cwds  []string
}

func (sp *spawned) spawn(cmd []string, cwd string, size api.Size, env []string, sink api.Sink) (api.Terminal, error) {
	sp.mu.Lock()
	sp.calls = append(sp.calls, cmd)
	sp.cwds = append(sp.cwds, cwd)
	sp.mu.Unlock()
	return sp.fakes.spawn(cmd, cwd, size, env, sink)
}

func runRestart(t *testing.T, c *client.Conn, restart bool, cmd ...string) string {
	t.Helper()
	var r api.RunResult
	if err := c.Call("run", api.RunParams{Command: cmd, Cwd: "/w", Restart: restart}, &r); err != nil {
		t.Fatalf("run %v: %v", cmd, err)
	}
	return r.ID
}

func TestARestartTerminalRunsAgainAfterACoreRestart(t *testing.T) {
	var sp spawned
	t.Chdir(t.TempDir())
	stop := serve(t, api.Options{Spawn: sp.spawn})
	c := dial(t, "core.sock")
	id := runRestart(t, c, true, "sh", "-l")
	stop()

	serve(t, api.Options{Spawn: sp.spawn})
	got := ls(t, dial(t, "core.sock"))
	if len(got) != 1 || got[0].ID != id || got[0].State != "alive" {
		t.Fatalf("after restart: %+v, want %s alive", got, id)
	}
	want := [][]string{{"sh", "-l"}, {"sh", "-l"}}
	if !reflect.DeepEqual(sp.calls, want) || !reflect.DeepEqual(sp.cwds, []string{"/w", "/w"}) {
		t.Errorf("spawned %v in %v, want the same command and cwd twice", sp.calls, sp.cwds)
	}
}

func TestWithoutRestartATerminalStaysExitedAfterACoreRestart(t *testing.T) {
	var sp spawned
	t.Chdir(t.TempDir())
	stop := serve(t, api.Options{Spawn: sp.spawn})
	c := dial(t, "core.sock")
	runRestart(t, c, false, "sleep")
	sp.term(0).sink.Output([]byte("bye"))
	stop()

	serve(t, api.Options{Spawn: sp.spawn})
	got := ls(t, dial(t, "core.sock"))
	if len(got) != 1 || got[0].State != "exited" || len(sp.calls) != 1 {
		t.Errorf("after restart: %+v with %d spawns, want exited and 1 spawn", got, len(sp.calls))
	}
}

func TestAKilledRestartTerminalIsNotRestarted(t *testing.T) {
	var sp spawned
	t.Chdir(t.TempDir())
	stop := serve(t, api.Options{Spawn: sp.spawn})
	c := dial(t, "core.sock")
	id := runRestart(t, c, true, "sleep")
	if err := c.Call("kill", api.KillParams{ID: id}, nil); err != nil {
		t.Fatal(err)
	}
	stop()

	serve(t, api.Options{Spawn: sp.spawn})
	got := ls(t, dial(t, "core.sock"))
	if len(got) != 1 || got[0].State != "exited" || len(sp.calls) != 1 {
		t.Errorf("after kill and restart: %+v with %d spawns, want exited and 1 spawn", got, len(sp.calls))
	}
}

func TestACrashedCoreRestartsTheTerminalAsWell(t *testing.T) {
	var sp spawned
	t.Chdir(t.TempDir())
	stop := serve(t, api.Options{Spawn: sp.spawn})
	runRestart(t, dial(t, "core.sock"), true, "sh")
	// The journal as a crash leaves it: the terminal alive, no Close, no snapshot.
	if err := os.CopyFS("crashed", os.DirFS("state")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove("crashed/core.lock"); err != nil {
		t.Fatal(err)
	}

	stop() // frees core.sock; "crashed" keeps what the journal held

	var sp2 spawned
	serve(t, api.Options{StateDir: "crashed", Spawn: sp2.spawn})
	got := ls(t, dial(t, "core.sock"))
	if len(got) != 1 || got[0].State != "alive" || len(sp2.calls) != 1 {
		t.Errorf("after a crash: %+v with %d spawns, want alive and 1 spawn", got, len(sp2.calls))
	}
}

func TestARestartThatCannotSpawnIsExited127AndCoreServes(t *testing.T) {
	var sp spawned
	t.Chdir(t.TempDir())
	stop := serve(t, api.Options{Spawn: sp.spawn})
	c := dial(t, "core.sock")
	runRestart(t, c, true, "sh")
	stop()

	serve(t, api.Options{Spawn: func(cmd []string, cwd string, size api.Size, env []string, sink api.Sink) (api.Terminal, error) {
		if cmd[0] == "sh" {
			return nil, errors.New("gone")
		}
		return sp.spawn(cmd, cwd, size, env, sink)
	}})
	c = dial(t, "core.sock")
	got := ls(t, c)
	if len(got) != 1 || got[0].State != "exited" || got[0].ExitCode != 127 {
		t.Errorf("after a failed restart: %+v, want exited with 127", got)
	}
	if id := run(t, c, "make"); id != "t2" {
		t.Errorf("core still serves: run gave %q, want t2", id)
	}
}

func TestRestartedTerminalsStartInNumberOrderAndTheirStreamAtZero(t *testing.T) {
	var sp spawned
	t.Chdir(t.TempDir())
	stop := serve(t, api.Options{Spawn: sp.spawn})
	c := dial(t, "core.sock")
	for _, cmd := range []string{"a", "b", "c"} {
		runRestart(t, c, true, cmd)
	}
	sp.term(0).sink.Output([]byte("old output"))
	stop()

	var sp2 spawned
	serve(t, api.Options{Spawn: sp2.spawn})
	c = dial(t, "core.sock")
	if want := [][]string{{"a"}, {"b"}, {"c"}}; !reflect.DeepEqual(sp2.calls, want) {
		t.Errorf("restart order %v, want %v", sp2.calls, want)
	}
	if err := c.SubscribeReplay("t1"); err != nil {
		t.Fatal(err)
	}
	sp2.term(0).sink.Output([]byte("new"))
	ev, err := c.Next()
	for err == nil && ev.Event != api.EvOutput {
		ev, err = c.Next()
	}
	if err != nil {
		t.Fatal(err)
	}
	if ev.Event != api.EvOutput || ev.Seq != 0 || string(ev.Data) != "new" {
		t.Errorf("first event after the restart %+v, want output new at seq 0 and no old tail", ev)
	}
}

func TestARefusedKillDoesNotMakeARestartTerminalFinal(t *testing.T) {
	var sp spawned
	t.Chdir(t.TempDir())
	stop := serve(t, api.Options{Spawn: sp.spawn})
	c := dial(t, "core.sock")
	id := runRestart(t, c, true, "claude")
	if err := c.Call("run", api.RunParams{Command: []string{"sub"}, Cwd: "/w", Parent: id}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call("kill", api.KillParams{ID: id}, nil); !errors.Is(err, api.ErrHasChildren) {
		t.Fatalf("kill with a live child: %v, want has_children", err)
	}
	stop()

	serve(t, api.Options{Spawn: sp.spawn})
	got := ls(t, dial(t, "core.sock"))
	if len(got) != 2 || got[0].ID != id || got[0].State != "alive" {
		t.Errorf("after restart: %+v, want %s alive again", got, id)
	}
}
