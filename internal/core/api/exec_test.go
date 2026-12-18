//go:build unix

package api_test

import (
	"bytes"
	"sync"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// recorder is a Sink that keeps what a terminal reported.
type recorder struct {
	mu   sync.Mutex
	out  bytes.Buffer
	code chan int
}

func newRecorder() *recorder { return &recorder{code: make(chan int, 1)} }

func (r *recorder) Output(p []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.out.Write(p)
}

func (r *recorder) AgentState(string, api.Prompt) {}

func (r *recorder) Exit(code int) { r.code <- code }

func (r *recorder) exit(t *testing.T) int {
	t.Helper()
	select {
	case c := <-r.code:
		return c
	case <-time.After(30 * time.Second):
		t.Fatal("the program never exited")
		return 0
	}
}

func (r *recorder) output() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.out.String()
}

func TestExecReportsOutputAndTheExitCode(t *testing.T) {
	r := newRecorder()
	if _, err := api.Exec([]string{"sh", "-c", "pwd; echo oops >&2; exit 3"}, t.TempDir(), api.Size{}, nil, r); err != nil {
		t.Fatal(err)
	}
	if code := r.exit(t); code != 3 {
		t.Errorf("exit code %d, want 3", code)
	}
	if got := r.output(); !bytes.Contains([]byte(got), []byte("oops")) || !bytes.Contains([]byte(got), []byte("/")) {
		t.Errorf("output %q, want the cwd and stderr", got)
	}
}

func TestExecTypesIntoTheProgram(t *testing.T) {
	r := newRecorder()
	term, err := api.Exec([]string{"sh", "-c", "read l; echo got $l"}, "", api.Size{}, nil, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := term.Write([]byte("hi\n")); err != nil {
		t.Fatal(err)
	}
	if code := r.exit(t); code != 0 || r.output() != "got hi\n" {
		t.Errorf("exit %d, output %q; want 0 and %q", code, r.output(), "got hi\n")
	}
}

func TestExecKillEndsTheProgramWith137(t *testing.T) {
	r := newRecorder()
	term, err := api.Exec([]string{"sleep", "60"}, "", api.Size{}, nil, r)
	if err != nil {
		t.Fatal(err)
	}
	if err := term.Kill(); err != nil {
		t.Fatal(err)
	}
	if code := r.exit(t); code != 137 {
		t.Errorf("exit code %d, want 137", code)
	}
}

func TestExecAddsTheExtraEnv(t *testing.T) {
	r := newRecorder()
	if _, err := api.Exec([]string{"sh", "-c", `printf %s "$AVAL_TERMINAL"`}, t.TempDir(), api.Size{}, []string{"AVAL_TERMINAL=t9"}, r); err != nil {
		t.Fatal(err)
	}
	r.exit(t)
	if got := r.output(); got != "t9" {
		t.Errorf("output %q, want t9", got)
	}
}

func TestExecOfAMissingProgramFails(t *testing.T) {
	if _, err := api.Exec([]string{"aval-no-such-program"}, "", api.Size{}, nil, newRecorder()); err == nil {
		t.Error("Exec of a missing program: nil error")
	}
}
