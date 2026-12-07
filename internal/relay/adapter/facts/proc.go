package facts

import (
	"os"
	"strconv"
	"strings"
)

// maxProcDepth bounds the walk up the process tree.
const maxProcDepth = 12

// ClaudePID returns the id of the nearest ancestor of start whose name
// contains "claude" (the process that survives /clear; hooks run under it,
// possibly through a shell), or 0 when there is none. parent returns the
// parent id and the name of a process.
func ClaudePID(start int, parent func(pid int) (ppid int, name string, ok bool)) int {
	pid, seen := start, map[int]bool{}
	for range maxProcDepth {
		ppid, _, ok := parent(pid)
		if !ok || ppid <= 1 || seen[ppid] {
			return 0
		}
		seen[pid] = true
		_, name, ok := parent(ppid)
		if !ok {
			return 0
		}
		if strings.Contains(strings.ToLower(name), "claude") {
			return ppid
		}
		pid = ppid
	}
	return 0
}

// OwnerID is the id of the Claude Code process above this one as text, or ""
// when it cannot be found.
func OwnerID() string {
	if pid := ClaudePID(os.Getpid(), parentOf); pid > 0 {
		return strconv.Itoa(pid)
	}
	return ""
}
