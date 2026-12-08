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

// startPty runs cmd on a new Unix PTY.
func startPty(cmd *exec.Cmd) (Pty, error) {
	ptmx, err := pty.Start(cmd)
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
