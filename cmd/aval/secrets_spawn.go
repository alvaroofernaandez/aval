package main

import (
	"errors"
	"io"
	"os/exec"
)

// runChild runs the command as a child of this process and returns its exit
// code as an exitCode error, so run ends with it. SIGINT and SIGTERM sent to
// aval reach the child (notifySignals).
func runChild(path string, argv, env []string, in io.Reader, out, errw io.Writer) error {
	cmd := exec.Command(path, argv[1:]...)
	cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = env, in, out, errw
	sigs, stop := notifySignals()
	defer stop()
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case s := <-sigs:
				_ = cmd.Process.Signal(s)
			case <-done:
				return
			}
		}
	}()
	err := cmd.Wait()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return exitCode(max(ee.ExitCode(), 1)) // -1: killed by a signal
	}
	return err
}
