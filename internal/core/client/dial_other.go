//go:build !windows

package client

import "net"

// dial opens the core's unix socket.
func dial(path string) (net.Conn, error) { return net.Dial("unix", path) }
