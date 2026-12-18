package agentstate

import (
	"sync"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/run"
)

// Timeout bounds how long a notification or a sound may take before core
// stops waiting for it.
const Timeout = 200 * time.Millisecond

// Sounder plays a named sound.
type Sounder interface{ Play(name string) error }

// Dispatcher tells the person that an agent is blocked or done.
type Dispatcher struct {
	Notifier run.Notifier     // the port of #46; nil: no notification
	Sounder  Sounder          // nil: no sound
	Config   Config           // set before the first Transition; SetConfig after
	Focused  func() bool      // a client window has the focus
	Now      func() time.Time // the clock for do-not-disturb hours
	Timeout  time.Duration    // 0 means Timeout

	mu sync.RWMutex // guards Config once the dispatcher is in use
	wg sync.WaitGroup
}

// Current is the config in use.
func (d *Dispatcher) Current() Config {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.Config
}

// SetConfig replaces the config used from the next Transition on.
func (d *Dispatcher) SetConfig(c Config) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Config = c
}

// Transition notifies about agent id's change, when it is to blocked or done,
// no client window is focused and it is not do-not-disturb time. It returns at
// once; the notification and the sound run on their own goroutine.
func (d *Dispatcher) Transition(id string, tr Transition) {
	cfg := d.Current()
	var text, sound string
	switch tr.To {
	case "blocked":
		text, sound = id+" is waiting for you", cfg.BlockedSound
	case "done":
		text, sound = id+" has finished", cfg.DoneSound
	default:
		return
	}
	if (d.Focused != nil && d.Focused()) || (d.Now != nil && cfg.Quiet(d.Now())) {
		return
	}
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		if d.Notifier != nil {
			d.bounded(func() { _ = d.Notifier.Notify(text) })
		}
		if cfg.Sound && d.Sounder != nil {
			d.bounded(func() { _ = d.Sounder.Play(sound) })
		}
	}()
}

// bounded runs f and stops waiting for it after the timeout; a failure to
// notify never matters to the caller.
func (d *Dispatcher) bounded(f func()) {
	limit := d.Timeout
	if limit == 0 {
		limit = Timeout
	}
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	t := time.NewTimer(limit)
	defer t.Stop()
	select {
	case <-done:
	case <-t.C:
	}
}

// Wait returns when the notifications started so far have finished or timed out.
func (d *Dispatcher) Wait() { d.wg.Wait() }
