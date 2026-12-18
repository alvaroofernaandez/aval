//go:build unix

package main

import (
	"bytes"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/term/pty"
)

// recSink keeps what a terminal reported.
type recSink struct {
	mu      sync.Mutex
	out     bytes.Buffer
	states  []string
	prompts []api.Prompt
	code    chan int
}

func newRecSink() *recSink { return &recSink{code: make(chan int, 1)} }

func (r *recSink) Output(p []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.out.Write(p)
}

func (r *recSink) AgentState(s string, p api.Prompt) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.states = append(r.states, s)
	r.prompts = append(r.prompts, p)
}

func (r *recSink) Exit(code int) { r.code <- code }

func (r *recSink) exit(t *testing.T) int {
	t.Helper()
	select {
	case c := <-r.code:
		return c
	case <-time.After(30 * time.Second):
		t.Fatal("the program never exited")
		return 0
	}
}

func (r *recSink) output() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.out.String()
}

func TestPTYTerminalRunsOnATerminal(t *testing.T) {
	r := newRecSink()
	term, err := spawnPTY([]string{"sh", "-c", "read l; [ -t 0 ] && echo tty $l; exit 3"}, t.TempDir(), api.Size{}, nil, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := term.Write([]byte("hi\n")); err != nil {
		t.Fatal(err)
	}
	if code := r.exit(t); code != 3 {
		t.Errorf("exit code %d, want 3", code)
	}
	if got := r.output(); !strings.Contains(got, "tty hi") {
		t.Errorf("output %q, want the program to see a terminal and the typed line", got)
	}
}

func TestPTYKillTakesTheWholeProcessGroup(t *testing.T) {
	r := newRecSink()
	term, err := spawnPTY([]string{"sh", "-c", "sleep 60 & echo child $!; wait"}, "", api.Size{}, nil, r)
	if err != nil {
		t.Fatal(err)
	}
	var child int
	deadline := time.After(30 * time.Second)
	tick := time.NewTicker(10 * time.Millisecond) // the output and the process table have no event to wait on
	defer tick.Stop()
	for child == 0 {
		if _, rest, ok := strings.Cut(r.output(), "child "); ok && strings.ContainsAny(rest, "\r\n") {
			child, _ = strconv.Atoi(strings.Fields(rest)[0])
			break
		}
		select {
		case <-tick.C:
		case <-deadline:
			t.Fatalf("no child pid in %q", r.output())
		}
	}
	if err := term.Kill(); err != nil {
		t.Fatal(err)
	}
	if code := r.exit(t); code != 137 {
		t.Errorf("exit code %d, want 137", code)
	}
	for !errors.Is(syscall.Kill(child, 0), syscall.ESRCH) {
		select {
		case <-tick.C:
		case <-deadline:
			t.Fatalf("the shell's child %d outlived Kill", child)
		}
	}
}

// blockSink stands for a core that is slow to take a state.
type blockSink struct {
	recSink
	release chan struct{}
}

func (b *blockSink) AgentState(s string, _ api.Prompt) {
	<-b.release
	b.recSink.AgentState(s, api.Prompt{})
}

func TestStatesNeverBlockThePTYReader(t *testing.T) {
	b := &blockSink{recSink: *newRecSink(), release: make(chan struct{})}
	h := newStateHandoff(b)
	done := make(chan struct{})
	go func() { // the PTY reader: it must never wait on the core
		for i := range 10000 {
			h.push(pty.Report{State: pty.State(strconv.Itoa(i))})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("onState blocked on a slow core")
	}
	close(b.release)
	h.close()
	b.mu.Lock()
	defer b.mu.Unlock()
	if n := len(b.states); n != 10000 || b.states[0] != "0" || b.states[n-1] != "9999" {
		t.Errorf("%d states reached the core, want all 10000 in order", n)
	}
}

func TestPTYStartsAtTheSizeAsked(t *testing.T) {
	r := newRecSink()
	if _, err := spawnPTY([]string{"sh", "-c", "stty size"}, t.TempDir(), api.Size{Rows: 30, Cols: 100}, nil, r); err != nil {
		t.Fatal(err)
	}
	r.exit(t)
	if got := r.output(); !strings.Contains(got, "30 100") {
		t.Errorf("output %q, want stty size to print 30 100", got)
	}
}

func TestPTYAddsTheExtraEnv(t *testing.T) {
	r := newRecSink()
	if _, err := spawnPTY([]string{"sh", "-c", `printf %s "$AVAL_TERMINAL"`}, t.TempDir(), api.Size{}, []string{"AVAL_TERMINAL=t9"}, r); err != nil {
		t.Fatal(err)
	}
	r.exit(t)
	if got := r.output(); !strings.Contains(got, "t9") {
		t.Errorf("output %q, want t9", got)
	}
}

func TestPTYResizeReachesTheProgram(t *testing.T) {
	r := newRecSink()
	term, err := spawnPTY([]string{"sh"}, t.TempDir(), api.Size{Rows: 30, Cols: 100}, nil, r)
	if err != nil {
		t.Fatal(err)
	}
	if err := term.Resize(25, 90); err != nil {
		t.Fatal(err)
	}
	if _, err := term.Write([]byte("stty size; exit\n")); err != nil {
		t.Fatal(err)
	}
	r.exit(t)
	if got := r.output(); !strings.Contains(got, "25 90") {
		t.Errorf("output %q, want stty size to print 25 90 after the resize", got)
	}
}

func TestStateHandoffCarriesThePrompt(t *testing.T) {
	r := newRecSink()
	h := newStateHandoff(r)
	h.push(pty.Report{State: pty.Blocked, Kind: "permission", Msg: "approve Bash: ls"})
	h.push(pty.Report{State: pty.Working})
	h.close()
	want := []api.Prompt{{Kind: "permission", Msg: "approve Bash: ls"}, {}}
	if !reflect.DeepEqual(r.prompts, want) {
		t.Errorf("prompts = %+v, want %+v", r.prompts, want)
	}
}
