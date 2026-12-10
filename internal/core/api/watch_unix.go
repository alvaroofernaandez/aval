//go:build unix

package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/alvaroofernaandez/aval/internal/diffreview"
)

// watchEvery is how often a watched repository is looked at: it is also the
// most diff.changed events one root sends.
const watchEvery = time.Second

// watchTimeout bounds one git status of the poller.
const watchTimeout = 10 * time.Second

// rootWatch is the poller of one repository root and the connections that
// watch it. Guarded by Server.mu.
type rootWatch struct {
	conns map[*conn]bool
	stop  chan struct{}
	last  [sha256.Size]byte
}

func (s *Server) reviewWatch(c *conn, params json.RawMessage) (any, *Error) {
	var p ReviewWatchParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	root, _, err := diffreview.Locate(p.Cwd)
	if err != nil {
		return nil, reviewError(err)
	}
	if c.sub == nil {
		return nil, errorf(ErrBadRequest, "review.watch needs a subscribed connection")
	}
	s.mu.Lock()
	w := s.watches[root]
	s.mu.Unlock()
	var base [sha256.Size]byte
	if w == nil { // the baseline is taken before the call returns: an edit right after it is seen
		if base, err = fingerprint(root); err != nil {
			return nil, errorf(ErrInternal, "%v", err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errorf(ErrInternal, "core is closing")
	}
	if w = s.watches[root]; w == nil {
		w = &rootWatch{conns: map[*conn]bool{}, stop: make(chan struct{}), last: base}
		if s.watches == nil {
			s.watches = map[string]*rootWatch{}
		}
		s.watches[root] = w
		if s.o.pollHook != nil {
			s.o.pollHook(root, true)
		}
		go s.poll(root, w)
	}
	w.conns[c] = true
	return struct{}{}, nil
}

func (s *Server) reviewUnwatch(c *conn, params json.RawMessage) (any, *Error) {
	var p ReviewWatchParams
	if e := decode(params, &p); e != nil {
		return nil, e
	}
	root, _, err := diffreview.Locate(p.Cwd)
	if err != nil {
		return nil, reviewError(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if w := s.watches[root]; w != nil {
		s.unwatch(root, w, c)
	}
	return struct{}{}, nil
}

// unwatch drops c from the watchers of root and stops the poller with the
// last one. Hold s.mu.
func (s *Server) unwatch(root string, w *rootWatch, c *conn) {
	delete(w.conns, c)
	if len(w.conns) == 0 {
		delete(s.watches, root)
		close(w.stop)
		if s.o.pollHook != nil {
			s.o.pollHook(root, false)
		}
	}
}

// unsubscribe ends the subscription of c and every watch it holds, when it
// hangs up. Hold s.mu.
func (s *Server) unsubscribe(c *conn) {
	delete(s.subs, c)
	s.syncRuns(nil)
	for root, w := range s.watches {
		if w.conns[c] {
			s.unwatch(root, w, c)
		}
	}
}

// poll looks at root once per watchEvery until its last watcher leaves and
// queues a diff.changed for the watchers when the fingerprint moved.
func (s *Server) poll(root string, w *rootWatch) {
	tick := time.NewTicker(watchEvery)
	defer tick.Stop()
	for {
		select {
		case <-w.stop:
			return
		case <-tick.C:
		}
		fp, err := fingerprint(root)
		if err != nil { // a repository that is gone or busy: look again next time
			continue
		}
		s.mu.Lock()
		if fp != w.last {
			w.last = fp
			for c := range w.conns {
				if c.sub != nil && !c.sub.q.push(Event{Event: EvDiff, Root: root}) {
					delete(s.subs, c)
					c.c.Close()
				}
			}
		}
		s.mu.Unlock()
	}
}

// fingerprint summarises the uncommitted state of the repository at root: its
// git status plus the size and mtime of every listed file, so a second edit
// of a file that is already modified changes it too.
func fingerprint(root string) ([sha256.Size]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), watchTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "status", "--porcelain=v1", "-z", "--untracked-files=all")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	h := sha256.New()
	h.Write(out)
	entries := bytes.Split(out, []byte{0})
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if len(e) < 4 {
			continue
		}
		if e[0] == 'R' || e[0] == 'C' || e[1] == 'R' || e[1] == 'C' {
			i++ // the next field is the origin path, not an entry
		}
		if fi, err := os.Lstat(filepath.Join(root, string(e[3:]))); err == nil {
			_ = binary.Write(h, binary.LittleEndian, [2]int64{fi.Size(), fi.ModTime().UnixNano()})
		}
	}
	var sum [sha256.Size]byte
	copy(sum[:], h.Sum(nil))
	return sum, nil
}
