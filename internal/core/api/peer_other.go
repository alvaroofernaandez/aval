//go:build !linux && !darwin

package api

import "net"

// peerUID has no peer credentials here. On Windows the named-pipe listener
// (#419, chain 2) admits only the current user through the pipe DACL.
func peerUID(*net.UnixConn) (int, error) { return -1, errNoPeerCred }
