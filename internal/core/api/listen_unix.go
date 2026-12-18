//go:build unix

package api

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
)

// listen opens the unix socket at path, mode 0600 in a 0700 folder. The
// caller holds the state dir lock, so a socket file left there is stale.
func listen(path string) (net.Listener, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, errors.Join(err, ln.Close())
	}
	return ln, nil
}

// conformanceEndpoint is the socket a conformance case listens on, in tmp.
func conformanceEndpoint(tmp string) string { return filepath.Join(tmp, "c.sock") }

// connPeerUID is the uid at the other end of a unix socket connection.
func connPeerUID(c net.Conn) (int, error) {
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return -1, errors.New("api: not a unix socket connection")
	}
	return peerUID(uc)
}
