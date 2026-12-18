package client

import (
	"errors"
	"net"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	"github.com/alvaroofernaandez/aval/internal/core/api"
)

// dialTimeout bounds the wait for a busy pipe instance.
const dialTimeout = 2 * time.Second

// dial opens the core's named pipe and refuses it unless its server process
// runs as this user: the pipe name is predictable, so another user could
// have created it first.
func dial(path string) (net.Conn, error) {
	timeout := dialTimeout
	c, err := winio.DialPipe(path, &timeout)
	if err != nil {
		return nil, err
	}
	if err := checkServer(func() (string, error) { return pipeServerSID(c) }, api.UserSID); err != nil {
		return nil, errors.Join(err, c.Close())
	}
	return c, nil
}

// pipeServerSID is the user SID of the process serving the pipe c.
func pipeServerSID(c net.Conn) (string, error) {
	f, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return "", errors.New("client: pipe connection has no handle")
	}
	var pid uint32
	if err := windows.GetNamedPipeServerProcessId(windows.Handle(f.Fd()), &pid); err != nil {
		return "", err
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(proc)
	var tok windows.Token
	if err := windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &tok); err != nil {
		return "", err
	}
	defer tok.Close()
	u, err := tok.GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}
