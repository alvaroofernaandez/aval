//go:build unix

package api

import (
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// Exec is a Spawner that runs cmd in its own process group with pipes, not a
// PTY: stdout and stderr reach the sink as output, Write feeds stdin. aval ctl
// serve runs terminals on PTYs; Exec is for byte-exact output, as tests want,
// and a program that wants a terminal sees none.
func Exec(cmd []string, cwd string, _ Size, env []string, sink Sink) (Terminal, error) {
	c := exec.Command(cmd[0], cmd[1:]...)
	c.Dir = cwd
	if env != nil {
		c.Env = append(os.Environ(), env...)
	}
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
		sink.Exit(ExitStatus(c.ProcessState))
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

// Resize does nothing: a program on pipes has no terminal size.
func (t execTerm) Resize(uint16, uint16) error { return nil }

type sinkWriter struct{ s Sink }

func (w sinkWriter) Write(p []byte) (int, error) {
	w.s.Output(p)
	return len(p), nil
}

// ExitStatus is the shell's convention for an ended process: its exit code,
// or 128 plus the signal that ended it.
func ExitStatus(ps *os.ProcessState) int {
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return ps.ExitCode()
}
