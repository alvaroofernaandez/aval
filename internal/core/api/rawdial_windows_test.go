package api_test

import (
	"net"
	"time"

	"github.com/Microsoft/go-winio"
)

// rawDial opens the endpoint without the client's handshake.
func rawDial(path string) (net.Conn, error) {
	timeout := 2 * time.Second
	return winio.DialPipe(path, &timeout)
}
