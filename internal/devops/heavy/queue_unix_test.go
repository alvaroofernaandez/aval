//go:build !windows

package heavy

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAcquireWaitsForTheHolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state", "heavy.lock")
	if h, busy := Holder(file); busy {
		t.Fatalf("a new queue is held by %q", h)
	}
	release, err := Acquire(file, "first job", func(string) { t.Error("the first one waited") })
	if err != nil {
		t.Fatal(err)
	}
	if h, busy := Holder(file); !busy || h != "first job" {
		t.Fatalf("holder = %q, %v", h, busy)
	}
	waiting, got := make(chan string, 1), make(chan error, 1)
	go func() {
		release, err := Acquire(file, "second job", func(h string) { waiting <- h })
		if err == nil {
			defer release()
		}
		got <- err
	}()
	select {
	case h := <-waiting:
		if h != "first job" {
			t.Fatalf("told to wait for %q", h)
		}
	case err := <-got:
		t.Fatalf("two jobs held the queue at once (%v)", err)
	}
	release()
	if err := <-got; err != nil {
		t.Fatal(err)
	}
}

func runJob(t *testing.T, dir, script string, env ...string) (int, string, string) {
	t.Helper()
	var out, errOut strings.Builder
	code, err := Run(RunOptions{
		Argv: []string{"/bin/sh", "-c", script}, Env: append([]string{"PATH=/usr/bin:/bin", "DIR=" + dir}, env...),
		Lock: filepath.Join(dir, "heavy.lock"), Last: filepath.Join(dir, "heavy.last"), Stdout: &out, Stderr: &errOut,
	})
	if err != nil {
		t.Fatal(err)
	}
	return code, out.String(), errOut.String()
}

func TestRunCapsWorkersAndReturnsTheExitCode(t *testing.T) {
	code, out, _ := runJob(t, t.TempDir(), `echo "$VITEST_MAX_WORKERS $TURBO_CONCURRENCY $GRADLE_OPTS"; exit 7`, "TURBO_CONCURRENCY=3", "GRADLE_OPTS=-Xmx1g")
	if code != 7 {
		t.Errorf("exit code = %d, want 7", code)
	}
	if want := "2 3 -Xmx1g -Dorg.gradle.daemon=false -Dorg.gradle.workers.max=2\n"; out != want {
		t.Errorf("env = %q, want %q", out, want)
	}
}

func TestRunNestedDoesNotWaitForItself(t *testing.T) {
	dir := t.TempDir()
	release, err := Acquire(filepath.Join(dir, "heavy.lock"), "outer", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if code, out, _ := runJob(t, dir, "echo inner", NestedEnv+"=1"); code != 0 || out != "inner\n" {
		t.Fatalf("nested run = %d, %q", code, out)
	}
}

func TestRunSaysWhenTheWatchdogEndedIt(t *testing.T) {
	code, _, errOut := runJob(t, t.TempDir(), `echo "ended 103 (5 processes)" > "$DIR/heavy.last"; kill -9 $$`)
	if code != 137 {
		t.Errorf("exit code = %d, want 137", code)
	}
	if !strings.Contains(errOut, "watchdog") || !strings.Contains(errOut, "ended 103") {
		t.Errorf("stderr = %q", errOut)
	}
	if _, _, errOut := runJob(t, t.TempDir(), "exit 1"); errOut != "" {
		t.Errorf("a plain failure blamed the watchdog: %q", errOut)
	}
}
