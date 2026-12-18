package api_test

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

// The core on Windows end to end: Listen on a pipe, a client says hello, and
// a second core on the same state dir is refused by the lock.
func TestTheCoreServesAPipeAndLocksItsStateDir(t *testing.T) {
	dir := t.TempDir()
	pipe := `\\.\pipe\aval-core-test-` + strconv.FormatInt(time.Now().UnixNano(), 36)
	s, err := api.Listen(api.Options{StateDir: dir, Socket: pipe})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve() }()
	t.Cleanup(func() {
		if err := errors.Join(s.Close(), <-done); err != nil {
			t.Error(err)
		}
	})
	c, err := client.Dial(pipe)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	c.Close()
	if _, err := api.Listen(api.Options{StateDir: dir, Socket: pipe + "-2"}); !errors.Is(err, api.ErrRunning) {
		t.Errorf("second Listen = %v, want ErrRunning", err)
	}
}
