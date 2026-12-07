//go:build !windows

package pty

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/term"
)

// helperRoles are programs the test binary plays when re-executed with
// PTY_HELPER set, so the tests need no shell script.
var helperRoles = map[string]func(){"agent": testAgent, "prober": testProber}

func TestMain(m *testing.M) {
	if role, ok := helperRoles[os.Getenv("PTY_HELPER")]; ok {
		role()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// helperCmd re-executes the test binary as role. It runs no tests even if
// the role is lost on the way (the #11 bench once re-ran itself that way and
// left 249 processes behind).
func helperCmd(role string, env ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(append(os.Environ(), "PTY_HELPER="+role), env...)
	return cmd
}

func TestHelperCmdRunsNoTestsAndKeepsItsRole(t *testing.T) {
	cmd := helperCmd("agent", "EXTRA=1")
	if !slices.Contains(cmd.Args, "-test.run=^$") {
		t.Errorf("args = %q, want -test.run=^$ so a lost role runs no tests", cmd.Args)
	}
	for _, kv := range []string{"PTY_HELPER=agent", "EXTRA=1"} {
		if !slices.Contains(cmd.Env, kv) {
			t.Errorf("env lacks %s", kv)
		}
	}
}

var agentStates = []State{Working, Blocked, Done, Idle}

// testAgent reads lines: "flood N" prints N bytes, flood-done and a done
// report,
// "states N" reports N OSC 7501 transitions, anything else is echoed as got:.
func testAgent() {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		cmd, arg, _ := strings.Cut(in.Text(), " ")
		n, _ := strconv.Atoi(arg)
		switch cmd {
		case "flood":
			chunk := bytes.Repeat([]byte("x"), 32<<10)
			for ; n > 0; n -= len(chunk) {
				os.Stdout.Write(chunk[:min(n, len(chunk))])
			}
			fmt.Print("\nflood-done\n\x1b]7501;state=done:app=claude-code\a")
		case "states":
			for i := range n {
				fmt.Printf("\x1b]7501;state=%s:app=claude-code\a", agentStates[i%len(agentStates)])
			}
		default:
			fmt.Println("got:" + in.Text())
		}
	}
}

func startAgent(t *testing.T, ringSize int, onState func(State)) *Session {
	t.Helper()
	s, err := Start(helperCmd("agent"), ringSize, onState)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// readUntil reads c until the output holds want, or fails at the deadline
// with what it saw.
func readUntil(t *testing.T, c *Client, want string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var got []byte
	for !bytes.Contains(got, []byte(want)) {
		data, err := c.Next(ctx)
		if err != nil {
			t.Fatalf("waiting for %q: %v; got %d bytes, tail %q", want, err, len(got), tail(got))
		}
		got = append(got, data...)
	}
	return got
}

func tail(b []byte) []byte { return b[max(0, len(b)-80):] }

func TestSessionKeepsOutputWhileDetachedAndReattaches(t *testing.T) {
	const ring = 64 << 10
	s := startAgent(t, ring, nil)
	c := s.Attach(0)
	c.Write([]byte("hello\n"))
	readUntil(t, c, "got:hello")
	off := c.Offset()
	c.Close()
	if _, err := c.Next(context.Background()); !errors.Is(err, ErrDetached) {
		t.Fatalf("Next after Close: %v, want ErrDetached", err)
	}

	s.Write([]byte("missed\n")) // output produced while nobody is attached
	c = s.Attach(off)
	readUntil(t, c, "got:missed")
	if !s.Alive() {
		t.Fatal("session died while detached")
	}
}

func TestSessionRingStaysBoundedWhileDetached(t *testing.T) {
	const ring = 64 << 10
	finished := make(chan State, 1)
	s := startAgent(t, ring, func(st State) { finished <- st })
	// Nobody attached: 1 MiB must flow through a 64 KiB ring without
	// blocking the program; it reports done when it has written it all.
	s.Write([]byte("flood 1048576\n"))
	select {
	case <-finished:
	case <-time.After(10 * time.Second):
		t.Fatal("the program blocked: no done report after the flood")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	got, err := s.Attach(0).Next(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != ring || !bytes.Contains(got, []byte("flood-done")) {
		t.Fatalf("scrollback = %d bytes ending %q, want the newest %d with flood-done", len(got), tail(got), ring)
	}
}

func TestSessionSurvives100Disconnections(t *testing.T) {
	s := startAgent(t, 64<<10, nil)
	var off int64
	for i := range 100 {
		line := fmt.Sprintf("cycle-%d", i)
		s.Write([]byte(line + "\n")) // written while no client is attached
		c := s.Attach(off)
		readUntil(t, c, "got:"+line+"\r\n")
		off = c.Offset()
		c.Close()
		if !s.Alive() {
			t.Fatalf("session died after %d disconnections", i+1)
		}
	}
}

func TestSessionDetects100StateTransitions(t *testing.T) {
	states := make(chan State, 200)
	s := startAgent(t, 64<<10, func(st State) { states <- st })
	s.Write([]byte("states 100\n"))
	want := make([]State, 100)
	for i := range want {
		want[i] = agentStates[i%len(agentStates)]
	}
	var got []State
	deadline := time.After(10 * time.Second)
	for len(got) < len(want) {
		select {
		case st := <-states:
			got = append(got, st)
		case <-deadline:
			t.Fatalf("detected %d of 100 transitions: %v", len(got), got)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("transitions out of order: %v", got)
	}
}

func TestClientCloseUnblocksNextFromAnotherGoroutine(t *testing.T) {
	s := startAgent(t, 64<<10, nil)
	c := s.Attach(0)
	s.Write([]byte("hello\n"))
	readUntil(t, c, "got:hello")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	errs := make(chan error, 1)
	go func() { _, err := c.Next(ctx); errs <- err }()
	c.Close() // the client's socket hung up while Next waits for output
	if err := <-errs; !errors.Is(err, ErrDetached) {
		t.Fatalf("Next while closed = %v, want ErrDetached", err)
	}
	if !s.Alive() {
		t.Fatal("closing a client ended the session")
	}
}

// testProber plays Claude Code at startup: it asks whether the terminal
// listens to OSC 7501 and prints, as reply:<quoted>, what comes back up to
// the string terminator. The PTY is raw so the reply is not echoed or held.
func testProber() {
	if _, err := term.MakeRaw(os.Stdin.Fd()); err != nil {
		fmt.Println("raw:", err)
		return
	}
	fmt.Print("\x1b]7501;?\a")
	var got []byte
	b := make([]byte, 1)
	for !bytes.HasSuffix(got, []byte("\x1b\\")) {
		if _, err := os.Stdin.Read(b); err != nil {
			return
		}
		got = append(got, b...)
	}
	fmt.Printf("reply:%q\r\n", got)
}

func TestSessionAnswersTheOSC7501Query(t *testing.T) {
	s, err := Start(helperCmd("prober"), 64<<10, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	want := `reply:"\x1b]7501;?:states=idle,working,done,blocked,error:kinds=permission,question,auth\x1b\\"`
	readUntil(t, s.Attach(0), want)
}
