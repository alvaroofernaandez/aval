package jobs

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The test binary doubles as the supervisor, the parent that starts a job and
// exits, and the job itself, chosen by its first argument.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "__supervise": // __supervise <dir> <id>
			os.Exit(exitCode(Manager{Dir: os.Args[2]}.Supervise(os.Args[3])))
		case "__noop": // a supervisor that dies without recording anything
			os.Exit(0)
		case "__parent": // __parent <dir> <release>: start a job, print its id, exit
			m := helperManager(os.Args[2], "__supervise")
			meta, err := m.Run([]string{self(), "__wait", os.Args[3]}, os.Args[2])
			if err == nil {
				fmt.Println(meta.ID)
			}
			os.Exit(exitCode(err))
		case "__wait": // __wait <release>: print, wait for the file, print
			fmt.Println("start")
			for tick := time.NewTicker(5 * time.Millisecond); ; <-tick.C {
				if _, err := os.Stat(os.Args[2]); err == nil {
					break
				}
			}
			fmt.Println("done")
			os.Exit(7)
		}
	}
	os.Exit(m.Run())
}

func exitCode(err error) int {
	if err != nil {
		return 1
	}
	return 0
}

func self() string { p, _ := os.Executable(); return p }

func helperManager(dir, mode string) Manager {
	return Manager{Dir: dir, Supervisor: []string{self(), mode, dir}}
}

// await polls cond until it holds; it fails with what was last seen.
func await(t *testing.T, what string, cond func() (bool, string)) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for tick := time.NewTicker(10 * time.Millisecond); ; <-tick.C {
		ok, seen := cond()
		if ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; last seen: %s", what, seen)
		}
	}
}

func awaitState(t *testing.T, m Manager, id, want string) Status {
	t.Helper()
	var st Status
	await(t, "job "+id+" to be "+want, func() (bool, string) {
		var err error
		st, err = m.Status(id)
		return err == nil && st.Name == want, fmt.Sprintf("%+v %v", st, err)
	})
	return st
}

func TestJob_SurvivesParentExit(t *testing.T) {
	dir, release := t.TempDir(), filepath.Join(t.TempDir(), "release")
	out, err := exec.Command(self(), "__parent", dir, release).Output()
	if err != nil {
		t.Fatalf("parent: %v", err)
	}
	id := strings.TrimSpace(string(out))
	m := helperManager(dir, "__supervise")

	// The parent has exited; the job is still there and still running.
	st := awaitState(t, m, id, "running")
	if st.Exit != nil {
		t.Fatalf("a running job has an exit code: %+v", st)
	}
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	st = awaitState(t, m, id, "finished")
	if st.Exit == nil || *st.Exit != 7 {
		t.Fatalf("exit = %v, want 7", st.Exit)
	}
}
