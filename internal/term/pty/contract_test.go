package pty

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/term"
)

// The Pty contract: every implementation startPty returns (the Unix PTY, the
// Windows ConPTY) must pass the same checks. Each system's CI runs the
// implementation it builds; windows-latest is the only proof of the ConPTY.

const contractWait = 10 * time.Second

func init() { helperRoles["contract"] = contractRole }

// contractRole prints "ready", then answers a line: "size" reports the
// terminal size as size=COLSxROWS, anything else is echoed as got:<line>.
func contractRole() {
	_, werr := os.Stdout.WriteString("ready\n")
	_, serr := os.Stdin.Stat()
	_, oerr := os.Stdout.Stat()
	_, rerr := os.Stdin.Read(make([]byte, 1))
	_ = os.WriteFile(diagPath+".child", []byte(fmt.Sprintf("write=%v stdinstat=%v stdoutstat=%v read=%v\n", werr, serr, oerr, rerr)), 0o644)
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		line := strings.TrimSpace(in.Text())
		if line == "size" {
			w, h, err := term.GetSize(os.Stdout.Fd())
			if err != nil {
				fmt.Println("size-error")
				continue
			}
			fmt.Printf("size=%dx%d\n", w, h)
			continue
		}
		fmt.Println("got:" + line)
	}
	fmt.Println("scan-ended", in.Err())
	time.Sleep(time.Second)
}

// seen collects what a Pty prints, read on a goroutine so a wait can time out.
type seen struct {
	mu  sync.Mutex
	buf bytes.Buffer
	end chan struct{}
	err error
	p   Pty
}

func collect(p Pty) *seen {
	s := &seen{end: make(chan struct{}), p: p}
	go func() {
		defer close(s.end)
		b := make([]byte, 4096)
		for {
			n, err := p.Read(b)
			s.mu.Lock()
			s.buf.Write(b[:n])
			s.mu.Unlock()
			if err != nil {
				s.mu.Lock()
				s.err = err
				s.mu.Unlock()
				return
			}
		}
	}()
	return s
}

func (s *seen) text() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// waitFor fails the test unless the output holds want before the deadline.
func (s *seen) waitFor(t *testing.T, want string) {
	t.Helper()
	deadline := time.Now().Add(contractWait)
	for !strings.Contains(s.text(), want) {
		select {
		case <-s.end:
			if strings.Contains(s.text(), want) {
				return
			}
			t.Fatalf("output ended before %q; got %q; wait=%v diag=%s child=%s", want, s.text(), s.p.Wait(), diagFile(), childFile())
		case <-time.After(10 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %q; got %q", want, s.text())
		}
	}
}

func startContract(t *testing.T) (Pty, *seen) {
	t.Helper()
	p, err := startPty(helperCmd("contract"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Kill(); _ = p.Close() })
	return p, collect(p)
}

func TestPtyContractStartShowsTheProgramOutput(t *testing.T) {
	_, out := startContract(t)
	out.waitFor(t, "ready")
}

func TestPtyContractWriteReachesTheProgram(t *testing.T) {
	p, out := startContract(t)
	out.waitFor(t, "ready")
	if _, err := p.Write([]byte("hello\r\n")); err != nil {
		t.Fatal(err)
	}
	out.waitFor(t, "got:hello")
}

func TestPtyContractResizeReachesTheProgram(t *testing.T) {
	p, out := startContract(t)
	out.waitFor(t, "ready")
	if err := p.Resize(30, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Write([]byte("size\r\n")); err != nil {
		t.Fatal(err)
	}
	out.waitFor(t, "size=100x30")
	if err := p.Resize(40, 120); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Write([]byte("size\r\n")); err != nil {
		t.Fatal(err)
	}
	out.waitFor(t, "size=120x40")
}

func TestPtyContractCloseEndsTheProgramAndTheOutput(t *testing.T) {
	p, out := startContract(t)
	out.waitFor(t, "ready")
	if err := p.Kill(); err != nil {
		t.Fatal(err)
	}
	waited := make(chan struct{})
	go func() { _ = p.Wait(); close(waited) }()
	select {
	case <-waited:
	case <-time.After(contractWait):
		t.Fatal("Wait did not return after Kill")
	}
	_ = p.Close()
	select {
	case <-out.end:
	case <-time.After(contractWait):
		t.Fatal("Read did not fail after Close")
	}
}

func TestPtyContractStartFailsForAMissingProgram(t *testing.T) {
	p, err := startPty(exec.Command("aval-no-such-program-for-the-pty-contract"))
	if err == nil {
		_ = p.Kill()
		_ = p.Close()
		t.Fatal("startPty succeeded for a program that does not exist")
	}
}

func diagFile() string {
	b, err := os.ReadFile(diagPath)
	if err != nil {
		return "none: " + err.Error()
	}
	return string(b)
}

func childFile() string {
	b, err := os.ReadFile(diagPath + ".child")
	if err != nil {
		return "none: " + err.Error()
	}
	return string(b)
}
