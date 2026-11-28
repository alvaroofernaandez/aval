package shot

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test binary stand in for a browser: with AVAL_FAKE_BROWSER
// set it behaves as the named fake instead of running the tests.
func TestMain(m *testing.M) {
	if mode := os.Getenv("AVAL_FAKE_BROWSER"); mode != "" {
		runFakeBrowser(mode)
		return
	}
	os.Exit(m.Run())
}

func fakeBrowserEnv(t *testing.T, mode string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	pidFile := t.TempDir() + "/pid"
	t.Setenv("AVAL_FAKE_BROWSER", mode)
	t.Setenv("AVAL_FAKE_PID", pidFile)
	return exe
}

func fakePID(t *testing.T) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(os.Getenv("AVAL_FAKE_PID")); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				return n
			}
		}
		<-time.After(10 * time.Millisecond)
	}
	t.Fatal("the fake browser never wrote its pid")
	return 0
}

func TestLaunch_KillsAHangingBrowser(t *testing.T) {
	exe := fakeBrowserEnv(t, "hang")
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	b, err := Launch(ctx, exe)
	if err == nil {
		b.Close()
		t.Fatal("a browser that never answers was accepted")
	}
	if aliveSupported && alive(fakePID(t)) {
		t.Fatal("the hung browser is still running")
	}
}
