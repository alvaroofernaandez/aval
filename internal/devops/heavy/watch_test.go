package heavy

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestTick(t *testing.T) {
	var log strings.Builder
	var killed []int
	last := filepath.Join(t.TempDir(), "state", "heavy.last")
	w := Watcher{
		Limits: DefaultLimits(16 * gb), Last: last, Log: &log,
		PS:   func() (string, error) { return crashed, nil },
		Free: func() (int, error) { return 60, nil },
		Kill: func(pid int) bool { killed = append(killed, pid); return true },
		Now:  func() time.Time { return time.Date(2026, 12, 27, 20, 45, 0, 0, time.UTC) },
	}

	w.Dry = true
	if ended, err := w.Tick(); ended || err != nil || killed != nil {
		t.Fatalf("dry run acted: %v, %v, %v", ended, err, killed)
	}
	if !strings.Contains(log.String(), "would end 103") {
		t.Fatalf("dry log = %q", log.String())
	}

	w.Dry = false
	if ended, err := w.Tick(); !ended || err != nil {
		t.Fatalf("ended = %v, %v", ended, err)
	}
	if want := []int{103, 104, 105, 106, 107}; !reflect.DeepEqual(killed, want) { // the root first: it must not start new workers
		t.Fatalf("killed %v, want %v", killed, want)
	}
	b, err := os.ReadFile(last)
	if err != nil || !strings.Contains(string(b), "ended 103 (5 processes, 4.4 GB)") || !strings.Contains(string(b), "turbo run test") {
		t.Fatalf("last = %q, %v", b, err)
	}

	w.PS = func() (string, error) {
		return "500 1 9000000 /Applications/Brave Browser.app/Contents/MacOS/Brave Browser\n", nil
	}
	w.Free, killed = func() (int, error) { return 1, nil }, nil
	if ended, _ := w.Tick(); ended || killed != nil {
		t.Fatalf("ended an app: %v", killed)
	}

	boom := errors.New("no ps")
	w.PS = func() (string, error) { return "", boom }
	if _, err := w.Tick(); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}
