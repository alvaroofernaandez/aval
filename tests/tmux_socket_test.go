package tests

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// tmuxSocket returns a tmux socket name no other test process or agent on the
// machine uses. The sockets live in one directory per user, so a name derived
// from t.TempDir() alone ("001" in every process) collides across runs and one
// run's kill-server removes the other's sessions. Process id plus a counter.
func tmuxSocket(t testing.TB, prefix string) string {
	t.Helper()
	return fmt.Sprintf("%s%d-%d", prefix, os.Getpid(), tmuxSocketSeq.Add(1))
}

var tmuxSocketSeq atomic.Int64

func TestTmuxSocketNamesAreUniqueAcrossProcesses(t *testing.T) {
	a, b := tmuxSocket(t, "x-"), tmuxSocket(t, "x-")
	isTrue(t, "names carry the process id: "+a, strings.Contains(a, "-"+strconv.Itoa(os.Getpid())+"-"))
	isTrue(t, "two names in one process differ", a != b)
}
