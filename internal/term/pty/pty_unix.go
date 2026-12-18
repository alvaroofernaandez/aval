//go:build !windows

package pty

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"github.com/creack/pty"
)

// unixPty is a program on a creack/pty master.
type unixPty struct {
	ptmx *os.File
	cmd  *exec.Cmd

	mu     sync.Mutex
	reaped bool // Wait returned: the pid, and so the group id, may be reused
}

// startPty runs cmd on a new Unix PTY, at rows by cols unless both are 0.
func startPty(cmd *exec.Cmd, rows, cols uint16) (Pty, error) {
	var size *pty.Winsize
	if rows != 0 || cols != 0 {
		size = &pty.Winsize{Rows: rows, Cols: cols}
	}
	ptmx, err := pty.StartWithSize(cmd, size)
	if err != nil {
		return nil, err
	}
	return &unixPty{ptmx: ptmx, cmd: cmd}, nil
}

func (p *unixPty) Read(b []byte) (int, error)  { return p.ptmx.Read(b) }
func (p *unixPty) Write(b []byte) (int, error) { return p.ptmx.Write(b) }
func (p *unixPty) Close() error                { return p.ptmx.Close() }

// ExitCode reads the state Wait left: 128 plus the signal, as a shell reports it.
func (p *unixPty) ExitCode() int {
	ps := p.cmd.ProcessState
	if ps == nil {
		return -1
	}
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return ps.ExitCode()
}

func (p *unixPty) Wait() error {
	err := p.cmd.Wait()
	p.mu.Lock()
	p.reaped = true
	p.mu.Unlock()
	return err
}

// Kill signals the process group only before Wait reaped the leader, so a
// recycled pid is never hit; the window between the reap and the flag is
// the length of one Wait return.
func (p *unixPty) Kill() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.reaped {
		return nil
	}
	if p.cmd.Process == nil {
		return nil
	}
	// The PTY made the program a session leader: its group is its pid.
	if err := syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

func (p *unixPty) Resize(rows, cols uint16) error {
	return pty.Setsize(p.ptmx, &pty.Winsize{Rows: rows, Cols: cols})
}
