package pty

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"sync"
)

// ErrDetached is returned by a Client used after Close.
var ErrDetached = errors.New("pty: client detached")

// Session is a program on a PTY that outlives its clients: a pump reads the
// PTY into a bounded ring whether or not a client is attached, so the program
// never blocks on a full PTY buffer and a client can come back for what it
// missed.
type Session struct {
	pty     Pty
	cmd     *exec.Cmd
	onState func(Report)

	mu     sync.Mutex
	ring   *ring
	wake   chan struct{} // closed and replaced on every change
	exited bool
}

// Start runs cmd on a new PTY, keeping the newest ringSize bytes of output.
// onState, if not nil, is called from the pump for every OSC 7501 report.
func Start(cmd *exec.Cmd, ringSize int, onState func(Report)) (*Session, error) {
	return StartSize(cmd, 0, 0, ringSize, onState)
}

// StartSize is Start with the PTY at rows by cols from the first byte; 0 by 0
// keeps the default size of the system.
func StartSize(cmd *exec.Cmd, rows, cols uint16, ringSize int, onState func(Report)) (*Session, error) {
	p, err := startPty(cmd, rows, cols)
	if err != nil {
		return nil, err
	}
	s := &Session{pty: p, onState: onState, ring: newRing(ringSize), wake: make(chan struct{})}
	go s.pump()
	return s, nil
}

func (s *Session) pump() {
	var osc oscParser
	buf := make([]byte, 32<<10)
	for {
		n, err := s.pty.Read(buf)
		if n > 0 {
			s.mu.Lock()
			s.ring.Write(buf[:n])
			s.notifyLocked()
			s.mu.Unlock()
			states := osc.Feed(buf[:n]) // after the ring: a report never runs ahead of the output
			for range osc.takeQueries() {
				_, _ = s.pty.Write([]byte(capabilityReply))
			}
			if s.onState != nil {
				for _, st := range states {
					s.onState(st)
				}
			}
		}
		if err != nil { // EOF or EIO: the program is gone
			_ = s.pty.Wait()
			s.mu.Lock()
			s.exited = true
			s.notifyLocked()
			s.mu.Unlock()
			return
		}
	}
}

func (s *Session) notifyLocked() {
	close(s.wake)
	s.wake = make(chan struct{})
}

// Write sends input to the program, as typed keys.
func (s *Session) Write(p []byte) (int, error) { return s.pty.Write(p) }

// Resize tells the program its terminal is now rows by cols.
func (s *Session) Resize(rows, cols uint16) error { return s.pty.Resize(rows, cols) }

// Alive reports whether the program is still running.
func (s *Session) Alive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.exited
}

// Kill ends the program and every process it started.
func (s *Session) Kill() error { return s.pty.Kill() }

// ExitCode is the program's exit status once it exited (see Pty); -1 before.
func (s *Session) ExitCode() int { return s.pty.ExitCode() }

// Close ends the program and releases the PTY.
func (s *Session) Close() error {
	_ = s.pty.Kill()
	return s.pty.Close()
}

// Attach returns a client that reads output from offset off: 0 for all the
// scrollback kept, or the Offset of an earlier client to resume it.
func (s *Session) Attach(off int64) *Client {
	return &Client{s: s, off: off, done: make(chan struct{})}
}

// Client is one attachment to a Session. Closing it leaves the Session alone.
// Next and Offset belong to one reader goroutine; Write and Close may be
// called from any goroutine.
type Client struct {
	s    *Session
	off  int64
	done chan struct{} // closed by Close
	once sync.Once
}

// Next blocks until there is output past the client's offset and returns it.
// It returns io.EOF once the program has exited and everything was read, and
// ErrDetached once the client is closed, even while it waits.
func (c *Client) Next(ctx context.Context) ([]byte, error) {
	for {
		if c.detached() {
			return nil, ErrDetached
		}
		c.s.mu.Lock()
		data, end := c.s.ring.Since(c.off)
		exited, wake := c.s.exited, c.s.wake
		c.s.mu.Unlock()
		if len(data) > 0 {
			c.off = end
			return data, nil
		}
		if exited {
			return nil, io.EOF
		}
		select {
		case <-wake:
		case <-c.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Write sends input to the program.
func (c *Client) Write(p []byte) (int, error) {
	if c.detached() {
		return 0, ErrDetached
	}
	return c.s.Write(p)
}

// Offset is where a new client resumes this one.
func (c *Client) Offset() int64 { return c.off }

// Close detaches the client; the program keeps running.
func (c *Client) Close() error {
	c.once.Do(func() { close(c.done) })
	return nil
}

func (c *Client) detached() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}
