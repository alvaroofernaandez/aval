//go:build unix

package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

// ttySet runs `aval secrets set K` with stdin on a fresh pty, types line on
// the other end once set reads, then types "after" once set returned. It
// returns set's error and everything the terminal showed.
func ttySet(t *testing.T, store secrets.Store, line string) (string, error) {
	t.Helper()
	ptmx, tty, err := pty.Open()
	if err != nil {
		t.Skipf("no pty: %v", err)
	}
	t.Cleanup(func() { ptmx.Close(); tty.Close() })
	var mu sync.Mutex
	var shown bytes.Buffer
	go func() {
		b := make([]byte, 256)
		for {
			n, err := ptmx.Read(b)
			mu.Lock()
			shown.Write(b[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	done := make(chan error, 1)
	go func() {
		var out, errb bytes.Buffer
		c := cmdIO{stdin: tty, stdout: &out, stderr: &errb, env: func(string) string { return "" }}
		done <- runSecrets([]string{"set", "K"}, c, secretsDeps{store: store})
	}()
	// Type once set has switched echo off, as a person would; a set that never
	// does gets typed into after 2s, so the assertions name the echo.
	for until := time.Now().Add(2 * time.Second); echoOn(t, tty) && time.Now().Before(until); {
		select {
		case err := <-done:
			t.Fatalf("set returned before reading: %v", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	if _, err := ptmx.Write([]byte(line + "\n")); err != nil {
		t.Fatal(err)
	}
	var setErr error
	select {
	case setErr = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("set never returned")
	}
	if _, err := ptmx.Write([]byte("after\n")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		s := shown.String()
		mu.Unlock()
		if strings.Contains(s, "after") || time.Now().After(deadline) {
			return s, setErr
		}
		<-time.After(10 * time.Millisecond) // a poll step under the deadline above
	}
}

func TestSecretsSetOnATTYHidesTheValueAndRestoresEcho(t *testing.T) {
	store := secrets.NewMemory()
	shown, err := ttySet(t, store, sentinel)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := store.Get("K"); v != sentinel {
		t.Errorf("stored %q, want %q", v, sentinel)
	}
	if strings.Contains(shown, sentinel) {
		t.Errorf("the terminal showed the value: %q", shown)
	}
	if !strings.Contains(shown, "after") {
		t.Errorf("echo is still off after set: the terminal showed %q", shown)
	}
}

func TestSecretsSetOnATTYRefusesAnEmptyValue(t *testing.T) {
	store := secrets.NewMemory()
	_, err := ttySet(t, store, "")
	if !errors.Is(err, errEmptySecret) {
		t.Errorf("err = %v, want errEmptySecret", err)
	}
	if _, gerr := store.Get("K"); !errors.Is(gerr, secrets.ErrNotFound) {
		t.Errorf("an empty value was stored (get: %v)", gerr)
	}
}

// echoOn reports whether the terminal echoes what is typed.
func echoOn(t *testing.T, tty *os.File) bool {
	t.Helper()
	st, err := unix.IoctlGetTermios(int(tty.Fd()), ioctlGetTermios)
	if err != nil {
		t.Fatal(err)
	}
	return st.Lflag&unix.ECHO != 0
}

func TestSecretsSetOnATTYRestoresEchoOnSIGINT(t *testing.T) {
	ptmx, tty, err := pty.Open()
	if err != nil {
		t.Skipf("no pty: %v", err)
	}
	t.Cleanup(func() { ptmx.Close(); tty.Close() })
	go func() { _, _ = io.Copy(io.Discard, ptmx) }()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "AVAL_SCRUB_CHILD=secrets-set")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for until := time.Now().Add(5 * time.Second); echoOn(t, tty); {
		if time.Now().After(until) {
			_ = cmd.Process.Kill()
			t.Fatal("set never switched echo off")
		}
		<-time.After(5 * time.Millisecond) // a poll step under the deadline above
	}
	_ = cmd.Process.Signal(syscall.SIGINT)
	_ = cmd.Wait()
	if !echoOn(t, tty) {
		t.Error("echo is still off after set was interrupted")
	}
}
