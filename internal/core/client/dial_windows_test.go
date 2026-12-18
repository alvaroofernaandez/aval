package client

import (
	"strconv"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
)

func TestDialAcceptsAPipeThisUserServes(t *testing.T) {
	path := `\\.\pipe\aval-client-test-` + strconv.FormatInt(time.Now().UnixNano(), 36)
	ln, err := winio.ListenPipe(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		if c, err := ln.Accept(); err == nil {
			defer c.Close()
			_, _ = c.Read(make([]byte, 1))
		}
	}()
	c, err := dial(path)
	if err != nil {
		t.Fatalf("dial own pipe: %v", err)
	}
	c.Close()
}
