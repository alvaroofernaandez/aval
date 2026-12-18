//go:build !windows

package pty

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	"github.com/creack/pty"
)

// unixPty is a program on a creack/pty master.
type unixPty struct {
	ptmx *os.File
	cmd  *exec.Cmd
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
func (p *unixPty) Wait() error                 { return p.cmd.Wait() }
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

func (p *unixPty) Kill() error {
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
