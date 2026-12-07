package api

import (
	"net"
	"syscall"
)

// peerUID is the uid of the process at the other end, from SO_PEERCRED.
func peerUID(c *net.UnixConn) (int, error) {
	uid := -1
	err := control(c, func(fd int) error {
		cred, err := syscall.GetsockoptUcred(fd, syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		if err == nil {
			uid = int(cred.Uid)
		}
		return err
	})
	return uid, err
}
