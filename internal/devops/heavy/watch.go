package heavy

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const (
	// every is how often the watchdog looks. The crash it prevents took about
	// five minutes from the first worker to a frozen screen.
	every = 3 * time.Second
	// settle is the wait after ending a tree, so memory is measured again
	// before a second one is ended.
	settle = 10 * time.Second
	// maxShown caps a command line in messages.
	maxShown = 160
)

// Watcher is the watchdog; a nil func is replaced by the real one.
type Watcher struct {
	Limits Limits
	Dry    bool
	Last   string // file that keeps the last ended tree, read by Run and status
	Log    io.Writer
	PS     func() (string, error)
	Free   func() (int, error) // percent of memory available
	Kill   func(pid int) bool
	Now    func() time.Time
	Sleep  func(time.Duration)
}

func (w Watcher) withDefaults() Watcher {
	if w.PS == nil {
		w.PS = PS
	}
	if w.Free == nil {
		w.Free = FreePercent
	}
	if w.Kill == nil {
		w.Kill = killPID
	}
	if w.Now == nil {
		w.Now = time.Now
	}
	if w.Sleep == nil {
		w.Sleep = time.Sleep
	}
	return w
}

// PS lists every process in the format ParsePS reads.
func PS() (string, error) {
	b, err := exec.Command("/bin/ps", "-axo", "pid=,ppid=,rss=,command=").Output()
	return string(b), err
}

// Tick looks once, and ends a tree when a limit is passed.
func (w Watcher) Tick() (ended bool, err error) {
	w = w.withDefaults()
	free, err := w.Free()
	if err != nil {
		return false, fmt.Errorf("read free memory: %w", err)
	}
	raw, err := w.PS()
	if err != nil {
		return false, fmt.Errorf("ps: %w", err)
	}
	t, why, ok := Pick(Trees(ParsePS(raw)), free, w.Limits)
	if !ok {
		return false, nil
	}
	what := fmt.Sprintf("%d (%d processes, %s): %s. Why: %s", t.Root.PID, len(t.PIDs), size(t.RSS), shown(t.Root.Cmd), why)
	now := w.Now().Format(time.DateTime)
	if w.Dry {
		fmt.Fprintf(w.Log, "%s would end %s\n", now, what)
		return false, nil
	}
	for _, pid := range t.PIDs { // the root first, so it starts no new workers
		w.Kill(pid)
	}
	line := now + " ended " + what + "\n"
	fmt.Fprint(w.Log, line)
	if err := writePrivate(w.Last, line); err != nil {
		return true, fmt.Errorf("record the ended tree: %w", err)
	}
	return true, nil
}

// Watch ticks for ever: launchd owns its life. A repeated error is logged once.
func (w Watcher) Watch() {
	w = w.withDefaults()
	last := ""
	for {
		ended, err := w.Tick()
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		if msg != "" && msg != last {
			fmt.Fprintf(w.Log, "%s %s\n", w.Now().Format(time.DateTime), msg)
		}
		last = msg
		if ended {
			w.Sleep(settle)
		} else {
			w.Sleep(every)
		}
	}
}

func shown(cmd string) string {
	if r := []rune(cmd); len(r) > maxShown {
		return string(r[:maxShown]) + "..."
	}
	return cmd
}

func writePrivate(file, text string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(text), 0o600)
}
