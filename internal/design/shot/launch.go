package shot

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Browser is a headless browser this package started.
type Browser struct {
	cmd *exec.Cmd
	dir string
	// WSURL is the browser-level DevTools endpoint.
	WSURL string
	// Addr is host:port of the DevTools HTTP and WebSocket server.
	Addr string
}

// Launch starts the browser headless on a free debugging port with a throwaway
// profile and returns once it reports its endpoint. When ctx ends first the
// process is killed and reaped.
func Launch(ctx context.Context, path string) (*Browser, error) {
	dir, err := os.MkdirTemp("", "aval-shot-*")
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path,
		"--headless=new", "--remote-debugging-port=0", "--user-data-dir="+dir,
		"--no-first-run", "--no-default-browser-check", "--disable-gpu", "--hide-scrollbars", "about:blank")
	own(cmd)
	if err := cmd.Start(); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("start %s: %w", path, err)
	}
	b := &Browser{cmd: cmd, dir: dir}
	addr, ws, err := waitEndpoint(ctx, dir)
	if err != nil {
		b.Close()
		return nil, err
	}
	b.Addr, b.WSURL = addr, ws
	return b, nil
}

// waitEndpoint polls DevToolsActivePort: line 1 is the port, line 2 the path.
func waitEndpoint(ctx context.Context, dir string) (addr, ws string, err error) {
	file := filepath.Join(dir, "DevToolsActivePort")
	for {
		if f, err := os.Open(file); err == nil {
			sc := bufio.NewScanner(f)
			var lines []string
			for sc.Scan() {
				lines = append(lines, strings.TrimSpace(sc.Text()))
			}
			f.Close()
			if len(lines) >= 2 && lines[0] != "" && lines[1] != "" {
				addr = "127.0.0.1:" + lines[0]
				return addr, "ws://" + addr + lines[1], nil
			}
		}
		select {
		case <-ctx.Done():
			return "", "", fmt.Errorf("the browser did not report a DevTools port: %w", ctx.Err())
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// Close kills the browser, waits for it and removes its profile. It is safe to
// call more than once.
func (b *Browser) Close() {
	if b.cmd == nil {
		return
	}
	kill(b.cmd)
	_ = b.cmd.Wait()
	b.cmd = nil
	// Chrome may still be flushing the profile for a moment after it died.
	for i := 0; i < 20; i++ {
		if os.RemoveAll(b.dir) == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}
