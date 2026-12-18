package pty

import "io"

// Pty is one program running on a pseudo-terminal, whatever the system makes
// it with: a Unix PTY (pty_unix.go) or a Windows ConPTY (pty_windows.go).
// Session owns the ring, the clients and the OSC reports; a Pty only moves
// bytes and manages the program. contract_test.go runs the same checks on
// every implementation.
type Pty interface {
	// Read returns the program's output; it fails once the program is gone
	// and everything was read, or after Close.
	io.Reader
	// Write sends input to the program, as typed keys.
	io.Writer
	// Resize tells the program its terminal is now rows by cols.
	Resize(rows, cols uint16) error
	// Wait blocks until the program exits and reaps it.
	Wait() error
	// Kill ends the program and every process it started while the program
	// runs (exit code 137); the PTY stays open until Close.
	Kill() error
	// ExitCode is the program's exit status once Wait returned: its exit
	// code, or 128 plus the signal that ended it; -1 when unknown.
	ExitCode() int
	// Close releases the PTY.
	Close() error
}
