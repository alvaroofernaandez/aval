package shot

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// tinyPNG is a valid 1x1 PNG.
const tinyPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

// runFakeBrowser is the body of the fake browser process.
func runFakeBrowser(mode string) {
	if p := os.Getenv("AVAL_FAKE_PID"); p != "" {
		_ = os.WriteFile(p, []byte(strconv.Itoa(os.Getpid())), 0o644)
	}
	switch mode {
	case "hang":
		<-time.After(time.Hour)
	case "serve":
		serveFakeCDP()
	}
	os.Exit(0)
}

// serveFakeCDP answers the few DevTools commands a run uses and writes
// DevToolsActivePort into the --user-data-dir it was given.
func serveFakeCDP() {
	var dir string
	for _, a := range os.Args[1:] {
		if v, ok := strings.CutPrefix(a, "--user-data-dir="); ok {
			dir = v
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.Exit(2)
	}
	width := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fakeSocket(w, r, &width)
	})
	port := ln.Addr().(*net.TCPAddr).Port
	_ = os.WriteFile(filepath.Join(dir, "DevToolsActivePort"), []byte(strconv.Itoa(port)+"\n/devtools/browser/fake\n"), 0o644)
	_ = http.Serve(ln, mux)
}

func fakeSocket(w http.ResponseWriter, r *http.Request, width *int) {
	sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	conn, rw, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
		base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n")
	_ = rw.Flush()
	for {
		raw, ok := fakeRead(rw)
		if !ok {
			return
		}
		var req struct {
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.Unmarshal(raw, &req)
		result := fakeResult(req.Method, req.Params, width)
		out, _ := json.Marshal(map[string]any{"id": req.ID, "result": result})
		fakeWrite(conn, out)
	}
}

func fakeResult(method string, params json.RawMessage, width *int) any {
	switch method {
	case "Target.createTarget":
		return map[string]string{"targetId": "T1"}
	case "Emulation.setDeviceMetricsOverride":
		var p struct{ Width int }
		_ = json.Unmarshal(params, &p)
		*width = p.Width
	case "Page.captureScreenshot":
		return map[string]string{"data": tinyPNG}
	case "Runtime.evaluate":
		var p struct{ Expression string }
		_ = json.Unmarshal(params, &p)
		var v any
		switch {
		case strings.Contains(p.Expression, "overlaps"):
			clipped := []string{}
			if c := os.Getenv("AVAL_FAKE_CLIPPED"); c != "" {
				clipped = append(clipped, c)
			}
			v = map[string]any{"clipped": clipped, "overlaps": []string{}}
		case strings.Contains(p.Expression, "readyState"):
			v = "complete"
		default:
			extra, _ := strconv.Atoi(os.Getenv("AVAL_FAKE_SCROLL_EXTRA"))
			v = map[string]int{"scrollWidth": *width + extra, "height": 1200}
		}
		return map[string]any{"result": map[string]any{"type": "object", "value": v}}
	}
	return map[string]any{}
}

func fakeRead(r *bufio.ReadWriter) ([]byte, bool) {
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, false
	}
	n := int(h[1] & 0x7f)
	switch n {
	case 126:
		var b [2]byte
		_, _ = io.ReadFull(r, b[:])
		n = int(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		_, _ = io.ReadFull(r, b[:])
		n = int(binary.BigEndian.Uint64(b[:]))
	}
	var mask [4]byte
	_, _ = io.ReadFull(r, mask[:])
	p := make([]byte, n)
	if _, err := io.ReadFull(r, p); err != nil {
		return nil, false
	}
	for i := range p {
		p[i] ^= mask[i%4]
	}
	if h[0]&0x0f == 8 {
		return nil, false
	}
	return p, true
}

func fakeWrite(w io.Writer, p []byte) {
	h := []byte{0x81}
	switch {
	case len(p) < 126:
		h = append(h, byte(len(p)))
	case len(p) < 1<<16:
		h = append(h, 126, 0, 0)
		binary.BigEndian.PutUint16(h[2:], uint16(len(p)))
	default:
		h = append(h, 127, 0, 0, 0, 0, 0, 0, 0, 0)
		binary.BigEndian.PutUint64(h[2:], uint64(len(p)))
	}
	_, _ = w.Write(append(h, p...))
}
