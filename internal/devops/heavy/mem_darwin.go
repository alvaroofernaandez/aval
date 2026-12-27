package heavy

import "golang.org/x/sys/unix"

// FreePercent is the share of memory macOS can still hand out: the number
// `memory_pressure` prints.
func FreePercent() (int, error) {
	v, err := unix.SysctlUint32("kern.memorystatus_level")
	return int(v), err
}

// Memory is the RAM installed, in bytes.
func Memory() (uint64, error) { return unix.SysctlUint64("hw.memsize") }
