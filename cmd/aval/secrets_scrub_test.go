package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

// TestMain lets the test binary stand in as the child `aval secrets exec`
// starts: with AVAL_SCRUB_CHILD set it prints what it was given, copies stdin
// to stdout and exits with CHILD_EXIT, instead of running the tests.
func TestMain(m *testing.M) {
	if os.Getenv("AVAL_SCRUB_CHILD") == "" {
		os.Exit(m.Run())
	}
	if os.Getenv("AVAL_SCRUB_CHILD") == "acp" { // an agent that lives until its stdin closes
		_ = os.WriteFile(os.Getenv("AVAL_CHILD_PID"), []byte(strconv.Itoa(os.Getpid())), 0o600)
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}
	if os.Getenv("AVAL_SCRUB_CHILD") == "secrets-set" { // `aval secrets set K` on this stdin
		c := cmdIO{stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr, env: os.Getenv}
		if err := runSecrets([]string{"set", "K"}, c, secretsDeps{store: secrets.NewMemory()}); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if os.Getenv("AVAL_SCRUB_CHILD") == "wait" {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt)
		fmt.Println("ready")
		<-sig
		os.Exit(130)
	}
	line := "env=" + os.Getenv("TOKEN") + " arg=" + strings.Join(os.Args[1:], ",") + "\n"
	fmt.Fprint(os.Stdout, line)
	fmt.Fprint(os.Stderr, "e:"+line)
	_, _ = io.Copy(os.Stdout, os.Stdin)
	code, _ := strconv.Atoi(os.Getenv("CHILD_EXIT"))
	os.Exit(code)
}

const scrubValue = "tok-SCRUBME-9876"

// scrubRun runs `exec TOKEN -- <this binary> {{secret:TOKEN}}` with the given
// stdin and TTY answer, and returns stdout, stderr and the error.
func scrubRun(t *testing.T, value, stdin string, tty func(w io.Writer) bool) (string, string, error) {
	t.Helper()
	t.Setenv("AVAL_SCRUB_CHILD", "1")
	st := secrets.NewMemory()
	if err := st.Set("TOKEN", value); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	d := secretsDeps{
		store: st, dir: t.TempDir(), spawn: runChild, tty: tty,
		exec: func(string, []string, []string) error {
			t.Error("the process was replaced; want a scrubbing parent")
			return nil
		},
	}
	c := cmdIO{stdin: strings.NewReader(stdin), stdout: &out, stderr: &errb, env: func(string) string { return "" }}
	err := runSecrets([]string{"exec", "TOKEN", "--", os.Args[0], "{{secret:TOKEN}}"}, c, d)
	return out.String(), errb.String(), err
}

func notTTY(io.Writer) bool { return false }

func TestSecretsExecScrubsPipedOutputAndKeepsTheExitCode(t *testing.T) {
	t.Setenv("CHILD_EXIT", "3")
	out, errb, err := scrubRun(t, scrubValue, "in:"+scrubValue+"\n", notTTY)
	var code exitCode
	if !errors.As(err, &code) || code != 3 {
		t.Errorf("err = %v, want exitCode 3", err)
	}
	want := "env=[secret:TOKEN] arg=[secret:TOKEN]\nin:[secret:TOKEN]\n"
	if out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if want := "e:env=[secret:TOKEN] arg=[secret:TOKEN]\n"; errb != want {
		t.Errorf("stderr = %q, want %q", errb, want)
	}
}

func TestSecretsExecScrubsOnlyTheStreamsThatAreNotTerminals(t *testing.T) {
	var out, errb bytes.Buffer
	var calls int
	// stdout is a terminal, stderr is not: the parent stays, stderr is scrubbed.
	t.Setenv("AVAL_SCRUB_CHILD", "1")
	st := secrets.NewMemory()
	_ = st.Set("TOKEN", scrubValue)
	d := secretsDeps{
		store: st, dir: t.TempDir(), spawn: runChild,
		tty:  func(w io.Writer) bool { return w == io.Writer(&out) },
		exec: func(string, []string, []string) error { calls++; return nil },
	}
	c := cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, env: func(string) string { return "" }}
	if err := runSecrets([]string{"exec", "TOKEN", "--", os.Args[0]}, c, d); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Error("the process was replaced although stderr is not a terminal")
	}
	if !strings.Contains(out.String(), scrubValue) {
		t.Error("stdout is a terminal and must be left alone")
	}
	if strings.Contains(errb.String(), scrubValue) || !strings.Contains(errb.String(), "[secret:TOKEN]") {
		t.Error("stderr is not a terminal and must be scrubbed")
	}
}

func TestSecretsExecDoesNotScrubAValueTooShortToRedactSafely(t *testing.T) {
	out, errb, err := scrubRun(t, "ab", "", notTTY)
	if err != nil {
		t.Fatal(err)
	}
	if want := "env=ab arg=ab\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if !strings.Contains(errb, "TOKEN") {
		t.Error("stderr does not name the secret that is not scrubbed")
	}
}
