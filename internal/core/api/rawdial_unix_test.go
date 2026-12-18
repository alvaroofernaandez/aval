//go:build unix

package api_test

import "net"

// rawDial opens the endpoint without the client's handshake.
func rawDial(path string) (net.Conn, error) { return net.Dial("unix", path) }
