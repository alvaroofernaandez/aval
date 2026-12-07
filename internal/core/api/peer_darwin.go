package api

import (
	"fmt"
	"net"
	"syscall"
)

// LOCAL_PEERCRED at level SOL_LOCAL fills a struct xucred: cr_version (0),
// cr_uid, cr_ngroups and the groups (<sys/un.h>, <sys/ucred.h>).
const solLocal, localPeerCred = 0, 0x1

// peerUID is the uid of the process at the other end. syscall has no getter
// for struct xucred, so it is read into the 32-byte ICMPv6Filter, whose first
// two uint32 words are cr_version and cr_uid; the kernel copies what fits.
func peerUID(c *net.UnixConn) (int, error) {
	uid := -1
	err := control(c, func(fd int) error {
		x, err := syscall.GetsockoptICMPv6Filter(fd, solLocal, localPeerCred)
		if err != nil {
			return err
		}
		if x.Filt[0] != 0 {
			return fmt.Errorf("api: unknown xucred version %d", x.Filt[0])
		}
		uid = int(x.Filt[1])
		return nil
	})
	return uid, err
}
