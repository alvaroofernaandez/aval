//go:build unix

package api

import (
	"io"
	"os/exec"
	"syscall"
	"time"
)

// Exec is a Spawner that runs cmd in its own process group with pipes, not a
// PTY: stdout and stderr reach the sink as output, Write feeds stdin. It
// stands in for the PTY session until that lands (#11); a program that wants
// a terminal sees none.
func Exec(cmd []string, cwd string, sink Sink) (Terminal, error) {
	c := exec.Command(cmd[0], cmd[1:]...)
	c.Dir = cwd
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out := sinkWriter{sink}
	c.Stdout, c.Stderr = out, out // the same writer: one Write at a time
	c.WaitDelay = 2 * time.Second // a child that keeps the pipes open
	in, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := c.Start(); err != nil {
		return nil, err
	}
	go func() {
		_ = c.Wait()
		sink.Exit(exitStatus(c))
	}()
	return execTerm{c, in}, nil
}

type execTerm struct {
	c  *exec.Cmd
	in io.WriteCloser
}

func (t execTerm) Write(p []byte) (int, error) { return t.in.Write(p) }

// Kill ends the whole process group, so a shell takes its children with it.
func (t execTerm) Kill() error { return syscall.Kill(-t.c.Process.Pid, syscall.SIGKILL) }

type sinkWriter struct{ s Sink }

func (w sinkWriter) Write(p []byte) (int, error) {
	w.s.Output(p)
	return len(p), nil
}

// exitStatus is the shell's convention: the exit code, or 128 plus the signal
// that ended the program.
func exitStatus(c *exec.Cmd) int {
	if ws, ok := c.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return c.ProcessState.ExitCode()
}
