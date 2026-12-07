package jobs

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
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
	if got, _ := m.Output(id); got != "start\ndone\n" {
		t.Fatalf("output = %q, want the job's own output", got)
	}
}

func TestAttach_CursorNoReplay(t *testing.T) {
	dir, release := t.TempDir(), filepath.Join(t.TempDir(), "release")
	out, err := exec.Command(self(), "__parent", dir, release).Output()
	if err != nil {
		t.Fatal(err)
	}
	id := strings.TrimSpace(string(out))
	m := helperManager(dir, "__supervise")

	var first string
	await(t, "the first output", func() (bool, string) {
		first, _ = m.Tail(id, "chain-a")
		return first != "", first
	})
	if first != "start\n" {
		t.Fatalf("first tail = %q", first)
	}
	if again, _ := m.Tail(id, "chain-a"); again != "" {
		t.Fatalf("second tail replayed %q", again)
	}
	if other, _ := m.Tail(id, "chain-b"); other != "start\n" {
		t.Fatalf("another chain read %q, want its own full read", other)
	}

	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	awaitState(t, m, id, "finished")
	if rest, _ := m.Tail(id, "chain-a"); rest != "done\n" {
		t.Fatalf("after the job ended tail = %q, want only the new output", rest)
	}
}

func TestJob_LostWhenTheSupervisorDiesUnrecorded(t *testing.T) {
	dir := t.TempDir()
	m := helperManager(dir, "__noop")
	meta, err := m.Run([]string{"never-runs"}, dir)
	if err != nil {
		t.Fatal(err)
	}
	st := awaitState(t, m, meta.ID, "lost")
	if st.State != relay.JobLost {
		t.Fatalf("state = %v, want JobLost", st.State)
	}
	var lost []string
	for _, j := range m.Ledger().Jobs {
		if j.State == relay.JobLost {
			lost = append(lost, j.ID)
		}
	}
	if len(lost) != 1 || lost[0] != meta.ID {
		t.Fatalf("ledger lost = %v, want [%s]", lost, meta.ID)
	}
}

func TestJob_KillEndsItAndTheLedgerSaysFinished(t *testing.T) {
	dir, release := t.TempDir(), filepath.Join(t.TempDir(), "never")
	m := helperManager(dir, "__supervise")
	meta, err := m.Run([]string{self(), "__wait", release}, dir)
	if err != nil {
		t.Fatal(err)
	}
	awaitState(t, m, meta.ID, "running")
	if err := m.Kill(meta.ID); err != nil {
		t.Fatalf("Kill: %v", err)
	}
	awaitState(t, m, meta.ID, "finished")
	if jobs := m.Ledger().Jobs; len(jobs) != 1 || jobs[0].State != relay.JobFinished {
		t.Fatalf("ledger = %+v, want the job finished", jobs)
	}
}

func TestJob_Errors(t *testing.T) {
	m := helperManager(t.TempDir(), "__supervise")
	if _, err := m.Run(nil, ""); !errors.Is(err, ErrNoArgv) {
		t.Errorf("Run(nil) = %v, want ErrNoArgv", err)
	}
	if _, err := m.Status("../x"); !errors.Is(err, ErrBadID) {
		t.Errorf("Status(../x) = %v, want ErrBadID", err)
	}
	if _, err := m.Status("j00000000"); !errors.Is(err, ErrUnknown) {
		t.Errorf("Status(unknown) = %v, want ErrUnknown", err)
	}
	if _, err := m.Tail("j00000000", "c"); !errors.Is(err, ErrUnknown) {
		t.Errorf("Tail(unknown) = %v, want ErrUnknown", err)
	}
}

func TestJob_TailRedactsSecrets(t *testing.T) {
	dir := t.TempDir()
	m := helperManager(dir, "__supervise")
	// Seed a finished job by hand: its log holds a credential.
	id := "jdeadbeef"
	if err := os.MkdirAll(filepath.Join(dir, id), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"meta.json": `{"id":"jdeadbeef","argv":["x"],"started":"2026-01-01T00:00:00Z"}`,
		"exit.json": `{"code":0}`,
		"out.log":   "token sk-ant-abcdefghijklmnopqrstuvwxyz0123 ok\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, id, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := m.Tail(id, "c")
	if err != nil || strings.Contains(got, "sk-ant") || !strings.Contains(got, "[redacted]") {
		t.Fatalf("Tail = %q, %v; want the credential masked", got, err)
	}
}
