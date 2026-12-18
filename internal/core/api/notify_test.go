//go:build unix

package api_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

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

func slicesClone(s []string) []string { return append([]string(nil), s...) }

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
