//go:build !windows

package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

func TestSecretsExecForwardsSIGINTToTheChild(t *testing.T) {
	t.Setenv("AVAL_SCRUB_CHILD", "wait") // the child prints one line, then waits for SIGINT
	st := secrets.NewMemory()
	_ = st.Set("TOKEN", scrubValue)
	pr, pw := io.Pipe()
	d := secretsDeps{store: st, dir: t.TempDir(), spawn: runChild, tty: notTTY}
	c := cmdIO{stdin: strings.NewReader(""), stdout: pw, stderr: io.Discard, env: func(string) string { return "" }}
	res := make(chan error, 1)
	go func() {
		err := runSecrets([]string{"exec", "TOKEN", "--", os.Args[0]}, c, d)
		pw.Close()
		res <- err
	}()
	// The first line proves the child runs, so the parent already catches signals.
	if _, err := bufio.NewReader(pr).ReadString('\n'); err != nil {
		t.Fatalf("child printed nothing: %v", err)
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	go io.Copy(io.Discard, pr)
	select {
	case err := <-res:
		var code exitCode
		if !errors.As(err, &code) || code != 130 {
			t.Errorf("err = %v, want exitCode 130 from the child", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the child never saw SIGINT")
	}
}
