//go:build unix

package api_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// wire is a raw client: the shared client is not safe for a reader goroutine
// next to calls, and Call drops the events that arrive during it.
type wire struct {
	t       *testing.T
	c       net.Conn
	r       *bufio.Reader
	id      int
	pending []string // diff.changed roots read while waiting for a reply
}

func dialWire(t *testing.T, sock string) *wire {
	t.Helper()
	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	w := &wire{t: t, c: c, r: bufio.NewReader(c)}
	if err := w.call("hello", api.Hello{Version: api.Version}); err != nil {
		t.Fatal(err)
	}
	return w
}

// read returns the next line as an Event and a Response, or an error at d.
func (w *wire) read(d time.Duration) (api.Event, api.Response, error) {
	w.c.SetReadDeadline(time.Now().Add(d))
	line, err := w.r.ReadBytes('\n')
	var e api.Event
	var r api.Response
	if err != nil {
		return e, r, err
	}
	if err := json.Unmarshal(line, &e); err != nil {
		return e, r, err
	}
	return e, r, json.Unmarshal(line, &r)
}

func (w *wire) call(method string, params any) error {
	w.id++
	b, _ := json.Marshal(params)
	req, _ := json.Marshal(api.Request{ID: uint64(w.id), Method: method, Params: b})
	if _, err := w.c.Write(append(req, '\n')); err != nil {
		return err
	}
	for {
		e, r, err := w.read(5 * time.Second)
		if err != nil {
			return err
		}
		switch {
		case e.Event == api.EvDiff:
			w.pending = append(w.pending, e.Root)
		case r.ID == uint64(w.id):
			if r.Error != nil {
				return r.Error
			}
			return nil
		}
	}
}

// next is the next diff.changed root, or false after d.
func (w *wire) next(d time.Duration) (string, bool) {
	if len(w.pending) > 0 {
		root := w.pending[0]
		w.pending = w.pending[1:]
		return root, true
	}
	deadline := time.Now().Add(d)
	for {
		e, _, err := w.read(time.Until(deadline))
		if err != nil {
			return "", false
		}
		if e.Event == api.EvDiff {
			return e.Root, true
		}
	}
}

func (w *wire) watch(method, cwd string) error {
	return w.call(method, api.ReviewWatchParams{Cwd: cwd})
}

func edit(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// within waits for one diff.changed of want; quiet waits that none comes.
func within(t *testing.T, w *wire, d time.Duration, want string) {
	t.Helper()
	root, ok := w.next(d)
	if !ok {
		t.Fatalf("no diff.changed within %v", d)
	}
	if root != want {
		t.Errorf("diff.changed root %q, want %q", root, want)
	}
}

func quiet(t *testing.T, w *wire, d time.Duration) {
	t.Helper()
	if root, ok := w.next(d); ok {
		t.Fatalf("unexpected diff.changed for %q", root)
	}
}

func TestReviewWatchSendsDiffChangedForEachEdit(t *testing.T) {
	r := reviewRepo(t)
	file := filepath.Join(r, ".gitignore")
	w := dialWire(t, start(t, api.Options{}))
	if err := w.call("subscribe", api.SubscribeParams{}); err != nil {
		t.Fatal(err)
	}
	if err := w.watch("review.watch", r); err != nil {
		t.Fatal(err)
	}
	quiet(t, w, 1500*time.Millisecond) // no edit, no event
	edit(t, file, "one\n")
	within(t, w, 3*time.Second, r)
	edit(t, file, "two!\n") // the file was already modified: its status line does not change
	within(t, w, 3*time.Second, r)

	if err := w.watch("review.unwatch", r); err != nil {
		t.Fatal(err)
	}
	edit(t, file, "three\n")
	quiet(t, w, 2500*time.Millisecond)
}

func TestReviewWatchNeedsASubscriptionAndARepository(t *testing.T) {
	r := reviewRepo(t)
	w := dialWire(t, start(t, api.Options{}))
	if err := w.watch("review.watch", r); !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("watch without subscribe = %v, want bad_request", err)
	}
	if err := w.call("subscribe", api.SubscribeParams{}); err != nil {
		t.Fatal(err)
	}
	if err := w.watch("review.watch", t.TempDir()); !errors.Is(err, api.ErrBadRequest) {
		t.Errorf("watch outside a repository = %v, want bad_request", err)
	}
}

func TestWatchersOfOneRootShareOnePollerUntilTheLastLeaves(t *testing.T) {
	r := reviewRepo(t)
	var mu sync.Mutex
	var log []string
	hook := func(root string, started bool) {
		mu.Lock()
		defer mu.Unlock()
		log = append(log, map[bool]string{true: "start ", false: "stop "}[started]+root)
	}
	closed := make(chan struct{}, 4)
	sock := start(t, api.WithConnClosed(api.WithPollers(api.Options{}, hook), func() { closed <- struct{}{} }))
	var ws []*wire
	for range 2 {
		w := dialWire(t, sock)
		if err := w.call("subscribe", api.SubscribeParams{}); err != nil {
			t.Fatal(err)
		}
		if err := w.watch("review.watch", r); err != nil {
			t.Fatal(err)
		}
		ws = append(ws, w)
	}
	snapshot := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), log...)
	}
	if got := snapshot(); len(got) != 1 || got[0] != "start "+r {
		t.Fatalf("pollers after two watchers = %q, want one start", got)
	}
	ws[0].c.Close() // a hang-up drops its watch; the other keeps the poller
	<-closed
	edit(t, filepath.Join(r, ".gitignore"), "edited\n")
	within(t, ws[1], 3*time.Second, r)
	if got := snapshot(); len(got) != 1 {
		t.Errorf("poller log after one hang-up = %q, want still one start", got)
	}
	ws[1].c.Close()
	<-closed
	if got := snapshot(); len(got) != 2 || got[1] != "stop "+r {
		t.Errorf("poller log after the last hang-up = %q, want a stop", got)
	}
}
