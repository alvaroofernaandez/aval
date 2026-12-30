//go:build !windows

package heavy

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func killPID(pid int) bool { return syscall.Kill(pid, syscall.SIGKILL) == nil }

// NestedEnv marks a command that already runs in the queue.
const NestedEnv = "AVAL_HEAVY"

// taskpolicy lowers the priority of a command and all it starts, so the
// person's own work (a video, the editor) keeps the fast cores.
const taskpolicy = "/usr/sbin/taskpolicy"

// Acquire waits for the queue and takes it. The kernel frees the lock when
// the process dies, so a crash never leaves it taken. waiting is called once,
// with who holds it, when the queue is busy.
func Acquire(file, holder string, waiting func(holder string)) (release func(), err error) {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err = flock(f, syscall.LOCK_EX|syscall.LOCK_NB); errors.Is(err, syscall.EWOULDBLOCK) {
		h, _ := os.ReadFile(file)
		waiting(string(h))
		err = flock(f, syscall.LOCK_EX)
	}
	if err == nil {
		err = os.WriteFile(file, []byte(holder), 0o600)
	}
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("heavy queue: %w", err)
	}
	return func() { f.Close() }, nil
}

func flock(f *os.File, how int) error {
	for {
		if err := syscall.Flock(int(f.Fd()), how); !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}

// Holder says who holds the queue; false when it is free.
func Holder(file string) (string, bool) {
	f, err := os.Open(file)
	if err != nil {
		return "", false
	}
	defer f.Close()
	if !errors.Is(flock(f, syscall.LOCK_SH|syscall.LOCK_NB), syscall.EWOULDBLOCK) {
		return "", false
	}
	b, _ := os.ReadFile(file)
	return string(b), true
}

// RunOptions configure Run.
type RunOptions struct {
	Argv           []string
	Env            []string
	Lock, Last     string
	Stdout, Stderr io.Writer
}

// Run takes the queue, runs the command and returns its exit code. A command
// that already runs in the queue runs directly: it would wait for itself.
func Run(o RunOptions) (int, error) {
	nested := lookup(o.Env, NestedEnv) != ""
	argv := o.Argv
	if !nested {
		wd, _ := os.Getwd()
		holder := fmt.Sprintf("pid %d since %s in %s: %s", os.Getpid(), time.Now().Format(time.TimeOnly), wd, shown(strings.Join(argv, " ")))
		release, err := Acquire(o.Lock, holder, func(h string) {
			fmt.Fprintf(o.Stderr, "aval heavy: waiting for the queue, held by %s\n", h)
		})
		if err != nil {
			return 0, err
		}
		defer release()
		if _, err := os.Stat(taskpolicy); err == nil {
			argv = append([]string{taskpolicy, "-c", "utility"}, argv...)
		}
	}
	before, _ := os.ReadFile(o.Last)

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env, cmd.Stdout, cmd.Stderr = capped(o.Env), o.Stdout, o.Stderr
	if !nested { // its own session, so a signal reaches everything it started
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
	err := wait(cmd, nested)

	if after, _ := os.ReadFile(o.Last); string(after) != string(before) {
		fmt.Fprintf(o.Stderr, "aval heavy: the memory watchdog acted during this job: %s", after)
		fmt.Fprintln(o.Stderr, "aval heavy: run it with fewer workers (jest needs --maxWorkers=1), not again as it was")
	}
	return exitCode(err)
}

// wait runs cmd to its end, passing on the signals this process gets. nested
// tells a plain child from the leader of its own session.
func wait(cmd *exec.Cmd, nested bool) error {
	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigs)
	if err := cmd.Start(); err != nil {
		return err
	}
	target := cmd.Process.Pid
	if !nested {
		target = -target
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case s := <-sigs:
				_ = syscall.Kill(target, s.(syscall.Signal))
			case <-done:
				return
			}
		}
	}()
	err := cmd.Wait()
	close(done)
	if !nested { // workers and daemons left behind still hold memory
		_ = syscall.Kill(target, syscall.SIGKILL)
	}
	return err
}

// exitCode reads how a command ended the way a shell does: 128 plus the
// signal when one ended it.
func exitCode(err error) (int, error) {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return 0, err
	}
	if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal()), nil
	}
	return exit.ExitCode(), nil
}

// capped adds the worker limits a tool reads from its environment; one the
// person set stays. jest reads none: its limit goes in the repository.
func capped(env []string) []string {
	out := append([]string{}, env...)
	for _, kv := range []string{"VITEST_MAX_WORKERS=2", "TURBO_CONCURRENCY=1"} {
		if k, _, _ := strings.Cut(kv, "="); lookup(env, k) == "" {
			out = append(out, kv)
		}
	}
	gradle := strings.TrimSpace(lookup(env, "GRADLE_OPTS") + " -Dorg.gradle.daemon=false -Dorg.gradle.workers.max=2")
	return append(out, "GRADLE_OPTS="+gradle, NestedEnv+"=1") // the last one wins
}

func lookup(env []string, key string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if k, v, _ := strings.Cut(env[i], "="); k == key {
			return v
		}
	}
	return ""
}
