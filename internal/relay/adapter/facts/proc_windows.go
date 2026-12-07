//go:build windows

package facts

import (
	"syscall"
	"unsafe"
)

// parentOf reads the parent id and executable name of pid from a toolhelp
// snapshot of the running processes (Windows has no ps). Verified by the
// windows-latest CI job only.
func parentOf(pid int) (int, string, bool) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, "", false
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		if int(e.ProcessID) == pid {
			return int(e.ParentProcessID), syscall.UTF16ToString(e.ExeFile[:]), true
		}
	}
	return 0, "", false
}
