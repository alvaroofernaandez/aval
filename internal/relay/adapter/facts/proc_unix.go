//go:build !windows

package facts

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// parentOf reads the parent id and command of pid with ps (macOS and Linux).
func parentOf(pid int) (int, string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "ppid=,comm=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, "", false
	}
	f := strings.Fields(strings.TrimSpace(string(out)))
	if len(f) < 2 {
		return 0, "", false
	}
	ppid, err := strconv.Atoi(f[0])
	if err != nil {
		return 0, "", false
	}
	return ppid, strings.Join(f[1:], " "), true
}
