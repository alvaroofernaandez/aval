package agentstate

import (
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu      sync.Mutex
	texts   []string
	sounds  []string
	release chan struct{} // when set, Notify blocks until it is closed
}

func (r *recorder) Notify(text string) error {
	if r.release != nil {
		<-r.release
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.texts = append(r.texts, text)
	return nil
}

func (r *recorder) Play(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sounds = append(r.sounds, name)
	return nil
}

func newDispatcher(r *recorder, cfg Config, focused bool) *Dispatcher {
	return &Dispatcher{
		Notifier: r, Sounder: r, Config: cfg,
		Focused: func() bool { return focused },
		Now:     func() time.Time { return t0 },
		Timeout: 20 * time.Millisecond,
	}
}

func TestNotifiesOnlyOnBlockedOrDone(t *testing.T) {
	var r recorder
	d := newDispatcher(&r, DefaultConfig(), false)
	for _, to := range []string{"working", "idle", "error", "blocked", "done"} {
		d.Transition("t1", Transition{From: "x", To: to, At: t0})
	}
	d.Wait()
	if len(r.texts) != 2 || !strings.Contains(r.texts[0], "t1") {
		t.Errorf("notifications = %q, want one for blocked and one for done", r.texts)
	}
}

func TestQuietWhileAClientWindowIsFocused(t *testing.T) {
	var r recorder
	d := newDispatcher(&r, DefaultConfig(), true)
	d.Transition("t1", Transition{To: "blocked", At: t0})
	d.Wait()
	if len(r.texts) != 0 {
		t.Errorf("notified with a focused window: %q", r.texts)
	}
}

func TestQuietDuringDoNotDisturb(t *testing.T) {
	cfg, err := ParseConfig(strings.NewReader("[dnd]\nstart = \"09:00\"\nend = \"11:00\"\n[sound]\nenabled = true\n"))
	if err != nil {
		t.Fatal(err)
	}
	var r recorder
	d := newDispatcher(&r, cfg, false)
	d.Transition("t1", Transition{To: "done", At: t0})
	d.Wait()
	if len(r.texts) != 0 || len(r.sounds) != 0 {
		t.Errorf("notified in do-not-disturb: %q %q", r.texts, r.sounds)
	}
}

func TestNoSoundByDefault(t *testing.T) {
	var r recorder
	d := newDispatcher(&r, DefaultConfig(), false)
	d.Transition("t1", Transition{To: "blocked", At: t0})
	d.Wait()
	if len(r.texts) != 1 || len(r.sounds) != 0 {
		t.Errorf("texts %q sounds %q, want one text and no sound", r.texts, r.sounds)
	}
}

func TestSoundWhenEnabled(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Sound = true
	var r recorder
	d := newDispatcher(&r, cfg, false)
	d.Transition("t1", Transition{To: "blocked", At: t0})
	d.Transition("t1", Transition{To: "done", At: t0})
	d.Transition("t1", Transition{To: "working", At: t0})
	d.Wait()
	slices.Sort(r.sounds) // each transition runs on its own goroutine
	if want := []string{"Glass", "Ping"}; !reflect.DeepEqual(r.sounds, want) {
		t.Errorf("sounds = %q, want %q", r.sounds, want)
	}
}

func TestTransitionNeverBlocks(t *testing.T) {
	r := recorder{release: make(chan struct{})}
	defer close(r.release)
	d := newDispatcher(&r, DefaultConfig(), false)
	done := make(chan struct{})
	go func() {
		d.Transition("t1", Transition{To: "blocked", At: t0})
		d.Wait() // a notifier that hangs is given up after the timeout
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a hung notifier blocked the dispatcher")
	}
}

func TestSetConfigAppliesToTheNextTransition(t *testing.T) {
	var r recorder
	d := newDispatcher(&r, DefaultConfig(), false)
	on, err := NewConfig(true, "Hero", "Glass", "", "")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); d.SetConfig(on) }() // races with Transition under -race if unguarded
	d.Transition("t0", Transition{To: "working", At: t0})
	wg.Wait()
	d.Transition("t1", Transition{To: "blocked", At: t0})
	d.Wait()
	d.SetConfig(DefaultConfig())
	d.Transition("t2", Transition{To: "blocked", At: t0})
	d.Wait()
	if !reflect.DeepEqual(r.sounds, []string{"Hero"}) {
		t.Errorf("sounds = %q, want Hero once: on after the first SetConfig, off after the second", r.sounds)
	}
}
