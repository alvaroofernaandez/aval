//go:build ptybench && !windows

package pty

// The bench's harness: a screen the bench types into and reads back, and the
// process numbers (RSS, CPU time, load average) it reports.

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// screen accumulates what the client paints; keys is the client's keyboard.
type screen struct {
	keys io.Writer
	mu   sync.Mutex
	buf  []byte
	wake chan struct{}
	err  error
}

func newScreen(r io.ReadWriter) *screen {
	s := &screen{keys: r, wake: make(chan struct{})}
	go func() {
		b := make([]byte, 64<<10)
		for {
			n, err := r.Read(b)
			s.mu.Lock()
			s.buf = append(s.buf, b[:n]...)
			s.err = err
			close(s.wake)
			s.wake = make(chan struct{})
			s.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return s
}

func (s *screen) mark() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.buf)
}

func (s *screen) waitFrom(mark int, want string) error {
	deadline := time.After(60 * time.Second)
	for {
		s.mu.Lock()
		found := bytes.Contains(s.buf[mark:], []byte(want))
		wake, err := s.wake, s.err
		tail := s.buf[max(mark, len(s.buf)-120):]
		s.mu.Unlock()
		if found {
			return nil
		}
		if err != nil {
			return fmt.Errorf("client output ended waiting for %q: %w", want, err)
		}
		select {
		case <-wake:
		case <-deadline:
			return fmt.Errorf("no %q within 60s; tail %q", want, tail)
		}
	}
}

// run types keys and waits for want to be painted after them.
func (s *screen) run(keys, want string) error {
	mark := s.mark()
	if _, err := s.keys.Write([]byte(keys)); err != nil {
		return err
	}
	return s.waitFrom(mark, want)
}

func waitFor(ok func() bool) error {
	deadline := time.Now().Add(10 * time.Second)
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for !ok() {
		if time.Now().After(deadline) {
			return fmt.Errorf("condition not met within 10s")
		}
		<-tick.C
	}
	return nil
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func ps(field string, pids []int) ([]string, error) {
	args := []string{"-o", field + "="}
	for _, p := range pids {
		args = append(args, "-p", strconv.Itoa(p))
	}
	cmd := exec.Command("ps", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	return strings.Fields(string(out)), err
}

func rss(pids []int) (int, error) {
	f, err := ps("rss", pids)
	total := 0
	for _, v := range f {
		n, _ := strconv.Atoi(v)
		total += n
	}
	return total, err
}

// cpuTime sums ps's cumulative CPU time ([[dd-]hh:]mm:ss.cc) of pids.
func cpuTime(pids []int) (time.Duration, error) {
	f, err := ps("time", pids)
	var total time.Duration
	for _, v := range f {
		var secs float64
		for _, part := range strings.Split(strings.ReplaceAll(v, "-", ":"), ":") {
			x, _ := strconv.ParseFloat(part, 64)
			secs = secs*60 + x
		}
		total += time.Duration(secs * float64(time.Second))
	}
	return total, err
}

func loadAvg() string {
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		return strings.Join(strings.Fields(string(b))[:3], " ")
	}
	cmd := exec.Command("sysctl", "-n", "vm.loadavg")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, _ := cmd.Output()
	return strings.Trim(strings.TrimSpace(string(out)), "{} ")
}
