package client

import "errors"

// ErrForeignServer is a core endpoint served by a process of another user: on
// Windows the pipe name is predictable, so another user could create it first.
var ErrForeignServer = errors.New("client: the core endpoint is served by another user")

// checkServer fails closed unless the server's user is ours.
func checkServer(serverSID, selfSID func() (string, error)) error {
	server, err := serverSID()
	if err != nil {
		return err
	}
	self, err := selfSID()
	if err != nil {
		return err
	}
	if server != self {
		return ErrForeignServer
	}
	return nil
}
