//go:build unix

package api

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/alvaroofernaandez/aval/internal/core/model"
)

// Options configure a server.
type Options struct {
	StateDir string // holds the lock and the model's store
	Socket   string // where to listen; see SocketPath
}

// Server is aval core behind its socket. It owns the model: every change is
// applied, then appended to the store, under mu.
type Server struct {
	o    Options
	ln   *net.UnixListener
	lock *os.File

	mu     sync.Mutex
	model  model.Model
	store  *model.Store
	closed bool
}

// Listen locks o.StateDir, loads and restores the model and listens on
// o.Socket (mode 0600, in a 0700 directory when it creates one). A state dir
// another server holds returns a *RunningError and touches nothing else.
func Listen(o Options) (*Server, error) {
	if err := os.MkdirAll(o.StateDir, 0o700); err != nil {
		return nil, err
	}
	lock, err := lockDir(o.StateDir)
	if err != nil {
		return nil, err
	}
	s := &Server{o: o, lock: lock}
	if err := s.open(); err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	return s, nil
}

func (s *Server) open() error {
	store, m, err := model.Load(s.o.StateDir)
	if err != nil {
		return err
	}
	m = m.Restore()
	if err := store.Snapshot(m); err != nil { // Restore changed the model without events
		return err
	}
	s.store, s.model = store, m
	if err := os.MkdirAll(filepath.Dir(s.o.Socket), 0o700); err != nil {
		return err
	}
	// The lock proves no server owns a socket file left here: a stale one.
	if err := os.Remove(s.o.Socket); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: s.o.Socket, Net: "unix"})
	if err != nil {
		return err
	}
	if err := os.Chmod(s.o.Socket, 0o600); err != nil {
		return errors.Join(err, ln.Close())
	}
	s.ln = ln
	return nil
}

// lockDir takes the exclusive lock of dir. The kernel drops it when the
// process dies, so a crash never leaves the state dir locked.
func lockDir(dir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, "core.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, &RunningError{Dir: dir}
		}
		return nil, err
	}
	return f, nil
}

// Close stops listening, snapshots the model and releases the lock.
func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	err := errors.Join(s.ln.Close(), s.store.Snapshot(s.model))
	s.mu.Unlock()
	return errors.Join(err, s.lock.Close())
}
