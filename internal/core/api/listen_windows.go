package api

import (
	"net"
	"path/filepath"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// listen opens the named pipe at path (\\.\pipe\...) in byte mode. Its DACL
// grants the current user only, and go-winio creates it with
// PIPE_REJECT_REMOTE_CLIENTS: that replaces the unix peer uid check.
func listen(path string) (net.Listener, error) {
	sid, err := UserSID()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(path, &winio.PipeConfig{SecurityDescriptor: pipeSDDL(sid), InputBufferSize: 1 << 16, OutputBufferSize: 1 << 16})
}

// pipeSDDL is a protected DACL with one entry: generic all for sid.
func pipeSDDL(sid string) string { return "D:P(A;;GA;;;" + sid + ")" }

// UserSID is the current process user's SID, as S-1-5-...
func UserSID() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

// conformanceEndpoint is the pipe a conformance case listens on, named after
// its temp dir so two runs never share it.
func conformanceEndpoint(tmp string) string {
	return `\\.\pipe\aval-conf-` + filepath.Base(tmp)
}

// connPeerUID has no uid on Windows: the pipe's DACL already admitted only
// this user.
func connPeerUID(net.Conn) (int, error) { return -1, errNoPeerCred }
