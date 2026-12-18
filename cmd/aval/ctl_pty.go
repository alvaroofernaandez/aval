package main

import (
	"context"
	"os"
	"os/exec"
	"sync"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/term/pty"
)

// ptyRing is the scrollback a PTY session keeps for clients that come back.
const ptyRing = 1 << 20

// spawnPTY is the core's Spawner: cmd on a PTY session (internal/term/pty).
// Output and agent states reach sink; the exit comes last, after every state.
func spawnPTY(cmd []string, cwd string, size api.Size, env []string, sink api.Sink) (api.Terminal, error) {
	c := exec.Command(cmd[0], cmd[1:]...)
	c.Dir = cwd
	if env != nil {
		c.Env = append(os.Environ(), env...)
	}
	states := newStateHandoff(sink)
	sess, err := pty.StartSize(c, size.Rows, size.Cols, ptyRing, states.push)
	if err != nil {
		states.close()
		return nil, err
	}
	reader := sess.Attach(0)
	go func() {
		for {
			p, err := reader.Next(context.Background())
			if len(p) > 0 {
				sink.Output(p)
			}
			if err != nil { // io.EOF: the program exited and was waited for
				break
			}
		}
		states.close()
		_ = sess.Close() // releases the PTY
		sink.Exit(sess.ExitCode())
	}()
	return ptyTerm{sess}, nil
}

type ptyTerm struct{ s *pty.Session }

func (t ptyTerm) Write(p []byte) (int, error) { return t.s.Write(p) }

func (t ptyTerm) Resize(rows, cols uint16) error { return t.s.Resize(rows, cols) }

// Kill ends the program and what it started, agent children included.
func (t ptyTerm) Kill() error { return t.s.Kill() }

// stateHandoff takes agent states from the PTY reader without ever blocking
// it and hands them to the sink in order, on a goroutine of its own.
type stateHandoff struct {
	sink  api.Sink
	mu    sync.Mutex
	queue []pty.Report
	ready chan struct{} // one signal is enough
	stop  chan struct{}
	done  chan struct{}
}

func newStateHandoff(sink api.Sink) *stateHandoff {
	h := &stateHandoff{sink: sink, ready: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	go h.run()
	return h
}

func (h *stateHandoff) push(s pty.Report) {
	h.mu.Lock()
	h.queue = append(h.queue, s)
	h.mu.Unlock()
	select {
	case h.ready <- struct{}{}:
	default:
	}
}

func (h *stateHandoff) run() {
	defer close(h.done)
	for {
		select {
		case <-h.ready:
		case <-h.stop:
			h.flush()
			return
		}
		h.flush()
	}
}

func (h *stateHandoff) flush() {
	h.mu.Lock()
	q := h.queue
	h.queue = nil
	h.mu.Unlock()
	for _, s := range q {
		h.sink.AgentState(string(s.State), api.Prompt{Kind: s.Kind, Msg: s.Msg})
	}
}

// close delivers the states still queued and stops the goroutine.
func (h *stateHandoff) close() {
	close(h.stop)
	<-h.done
}
