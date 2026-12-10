//go:build !windows

package pty

import (
	"os"
	"os/exec"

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

func (p *unixPty) Kill() error {
	if p.cmd.Process == nil {
		return nil
	}
	return p.cmd.Process.Kill()
}

func (p *unixPty) Resize(rows, cols uint16) error {
	return pty.Setsize(p.ptmx, &pty.Winsize{Rows: rows, Cols: cols})
}
