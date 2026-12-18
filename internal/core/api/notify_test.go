//go:build unix

package api_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/agentstate"
	"github.com/alvaroofernaandez/aval/internal/core/api"
)

type sounds struct {
	mu    sync.Mutex
	names []string
}

func (s *sounds) Play(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.names = append(s.names, name)
	return nil
}

func (s *sounds) played() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.names)
}

func TestNotifyGetAnswersTheLiveConfigAndItsPath(t *testing.T) {
	d := &agentstate.Dispatcher{Config: agentstate.DefaultConfig()}
	c := dial(t, start(t, api.Options{Notify: d, NotifyPath: "/home/u/.config/aval/notify.toml"}))
	var got api.NotifySettings
	if err := c.Call("notify.get", nil, &got); err != nil {
		t.Fatal(err)
	}
	want := api.NotifySettings{Sound: api.NotifySound{Enabled: false, Blocked: "Ping", Done: "Glass"}, Path: "/home/u/.config/aval/notify.toml"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("notify.get = %+v, want %+v", got, want)
	}
}

func TestNotifySetStoresAndAppliesTheSettings(t *testing.T) {
	var fs fakes
	var played sounds
	var saved []agentstate.Config
	d := &agentstate.Dispatcher{Sounder: &played, Config: agentstate.DefaultConfig()}
	sock := start(t, api.Options{Spawn: fs.spawn, Notify: d, NotifyPath: "/n.toml", NotifySave: func(c agentstate.Config) error {
		saved = append(saved, c)
		return nil
	}})
	c := dial(t, sock)
	sub := dial(t, sock)
	if err := sub.Subscribe(); err != nil {
		t.Fatal(err)
	}
	run(t, dial(t, sock), "claude")

	on := api.NotifySettings{Sound: api.NotifySound{Enabled: true, Blocked: "Hero", Done: "Glass"}, DND: &api.NotifyDND{Start: "22:00", End: "08:00"}}
	var stored api.NotifySettings
	if err := c.Call("notify.set", on, &stored); err != nil {
		t.Fatal(err)
	}
	on.Path = "/n.toml"
	var got api.NotifySettings
	if err := c.Call("notify.get", nil, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stored, on) || !reflect.DeepEqual(got, on) || len(saved) != 1 {
		t.Fatalf("notify.set = %+v, then notify.get = %+v, saved %d; want %+v saved once", stored, got, len(saved), on)
	}

	// No quiet hours, so the sound plays at any time of the test.
	if err := c.Call("notify.set", api.NotifySettings{Sound: api.NotifySound{Enabled: true, Blocked: "Hero", Done: "Glass"}}, nil); err != nil {
		t.Fatal(err)
	}
	blockOnce(t, &fs, sub, 0)
	d.Wait()
	if err := c.Call("notify.set", api.NotifySettings{Sound: api.NotifySound{Enabled: false, Blocked: "Hero", Done: "Glass"}}, nil); err != nil {
		t.Fatal(err)
	}
	blockOnce(t, &fs, sub, 0)
	d.Wait()
	if p := played.played(); !reflect.DeepEqual(p, []string{"Hero"}) {
		t.Errorf("sounds = %q, want Hero once: with sound on, not after it was turned off", p)
	}
}

func TestNotifySetRefusesAnInvalidKeyAndSavesNothing(t *testing.T) {
	saves := 0
	d := &agentstate.Dispatcher{Config: agentstate.DefaultConfig()}
	c := dial(t, start(t, api.Options{Notify: d, NotifySave: func(agentstate.Config) error { saves++; return nil }}))
	err := c.Call("notify.set", api.NotifySettings{Sound: api.NotifySound{Enabled: true, Blocked: "../x", Done: "Glass"}}, nil)
	var ae *api.Error
	if !errors.Is(err, api.ErrBadRequest) || !errors.As(err, &ae) || !strings.Contains(ae.Message, "sound.blocked") {
		t.Fatalf("notify.set with a bad name = %v, want bad_request naming sound.blocked", err)
	}
	var got api.NotifySettings
	if err := c.Call("notify.get", nil, &got); err != nil {
		t.Fatal(err)
	}
	if saves != 0 || got.Sound.Blocked != "Ping" {
		t.Errorf("after a refused set: %d saves, blocked %q; want nothing saved and Ping kept", saves, got.Sound.Blocked)
	}
}

func TestNotifySetKeepsTheLiveConfigWhenTheSaveFails(t *testing.T) {
	d := &agentstate.Dispatcher{Config: agentstate.DefaultConfig()}
	c := dial(t, start(t, api.Options{Notify: d, NotifySave: func(agentstate.Config) error { return errors.New("disk full") }}))
	err := c.Call("notify.set", api.NotifySettings{Sound: api.NotifySound{Enabled: true, Blocked: "Ping", Done: "Glass"}}, nil)
	if !errors.Is(err, api.ErrInternal) {
		t.Fatalf("notify.set with a failing save = %v, want internal", err)
	}
	var got api.NotifySettings
	if err := c.Call("notify.get", nil, &got); err != nil {
		t.Fatal(err)
	}
	if got.Sound.Enabled {
		t.Errorf("sound enabled after a failed save: the live config must match the file")
	}
}

func TestNotifyAdoptsAHandEditBeforeAnsweringOrReplacing(t *testing.T) {
	var saved []agentstate.Config
	file := agentstate.DefaultConfig()
	edited, err := agentstate.NewConfig(false, "Ping", "Glass", "22:00", "08:00")
	if err != nil {
		t.Fatal(err)
	}
	d := &agentstate.Dispatcher{Config: file}
	c := dial(t, start(t, api.Options{Notify: d,
		NotifyLoad: func() (agentstate.Config, error) { return file, nil },
		NotifySave: func(c agentstate.Config) error { saved = append(saved, c); file = c; return nil }}))
	file = edited // a hand edit after core started

	var got api.NotifySettings
	if err := c.Call("notify.get", nil, &got); err != nil {
		t.Fatal(err)
	}
	if got.DND == nil || got.DND.Start != "22:00" {
		t.Fatalf("notify.get after a hand edit = %+v, want the file's dnd 22:00-08:00", got)
	}
	if _, _, ok := d.Current().DND(); !ok {
		t.Errorf("the live config did not adopt the hand edit")
	}
	got.Sound.Enabled = true
	if err := c.Call("notify.set", got, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := saved[0].DND(); !ok || !saved[0].Sound {
		t.Errorf("saved %+v, want sound on with the hand-edited dnd kept", saved[0])
	}
}

func TestNotifyRefusesAnUnreadableFileAndKeepsIt(t *testing.T) {
	saves := 0
	bad := &agentstate.KeyError{Key: "sound.blocked"}
	d := &agentstate.Dispatcher{Config: agentstate.DefaultConfig()}
	c := dial(t, start(t, api.Options{Notify: d,
		NotifyLoad: func() (agentstate.Config, error) { return agentstate.Config{}, bad },
		NotifySave: func(agentstate.Config) error { saves++; return nil }}))
	for _, m := range []string{"notify.get", "notify.set"} {
		err := c.Call(m, api.NotifySettings{Sound: api.NotifySound{Enabled: true, Blocked: "Ping", Done: "Glass"}}, nil)
		var ae *api.Error
		if !errors.Is(err, api.ErrBadRequest) || !errors.As(err, &ae) || !strings.Contains(ae.Message, "sound.blocked") {
			t.Errorf("%s over an invalid notify.toml = %v, want bad_request naming sound.blocked", m, err)
		}
	}
	if saves != 0 {
		t.Errorf("notify.set overwrote an invalid notify.toml %d times; the hand edit must be kept", saves)
	}
}

func TestNotifyReportsAFileReadFailureAsInternal(t *testing.T) {
	d := &agentstate.Dispatcher{Config: agentstate.DefaultConfig()}
	c := dial(t, start(t, api.Options{Notify: d,
		NotifyLoad: func() (agentstate.Config, error) { return agentstate.Config{}, errors.New("permission denied") }}))
	if err := c.Call("notify.get", nil, nil); !errors.Is(err, api.ErrInternal) {
		t.Errorf("notify.get when notify.toml cannot be read = %v, want internal", err)
	}
}

// nextNotify is the next notify.changed within d, or false.
func nextNotify(w *wire, d time.Duration) (api.Event, bool) {
	deadline := time.Now().Add(d)
	for {
		e, _, err := w.read(time.Until(deadline))
		if err != nil {
			return api.Event{}, false
		}
		if e.Event == api.EvNotify {
			return e, true
		}
	}
}

func TestNotifyChangedReachesSubscribersOnASetAndOnAHandEdit(t *testing.T) {
	file := agentstate.DefaultConfig()
	d := &agentstate.Dispatcher{Config: file}
	sock := start(t, api.Options{Notify: d, NotifyPath: "/n.toml",
		NotifyLoad: func() (agentstate.Config, error) { return file, nil },
		NotifySave: func(c agentstate.Config) error { file = c; return nil }})
	sub := dialWire(t, sock)
	if err := sub.call("subscribe", api.SubscribeParams{}); err != nil {
		t.Fatal(err)
	}
	c := dial(t, sock)

	on := api.NotifySettings{Sound: api.NotifySound{Enabled: true, Blocked: "Ping", Done: "Glass"}}
	if err := c.Call("notify.set", on, nil); err != nil {
		t.Fatal(err)
	}
	on.Path = "/n.toml"
	if e, ok := nextNotify(sub, 3*time.Second); !ok || e.Notify == nil || !reflect.DeepEqual(*e.Notify, on) {
		t.Fatalf("after notify.set: notify.changed = %+v (%v), want %+v", e.Notify, ok, on)
	}

	if err := c.Call("notify.get", nil, nil); err != nil { // the file did not change: no event
		t.Fatal(err)
	}
	edited, err := agentstate.NewConfig(true, "Ping", "Glass", "22:00", "08:00")
	if err != nil {
		t.Fatal(err)
	}
	file = edited
	if err := c.Call("notify.get", nil, nil); err != nil {
		t.Fatal(err)
	}
	e, ok := nextNotify(sub, 3*time.Second)
	if !ok || e.Notify == nil || e.Notify.DND == nil || e.Notify.DND.Start != "22:00" {
		t.Fatalf("after a hand edit: notify.changed = %+v (%v), want the file's dnd and only one event for the unchanged get", e.Notify, ok)
	}
}
