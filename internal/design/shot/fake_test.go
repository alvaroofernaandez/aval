package shot

import (
	"os"
	"strconv"
	"time"
)

// runFakeBrowser is the body of the fake browser process.
func runFakeBrowser(mode string) {
	if p := os.Getenv("AVAL_FAKE_PID"); p != "" {
		_ = os.WriteFile(p, []byte(strconv.Itoa(os.Getpid())), 0o644)
	}
	switch mode {
	case "hang":
		time.Sleep(time.Hour)
	}
	os.Exit(0)
}
