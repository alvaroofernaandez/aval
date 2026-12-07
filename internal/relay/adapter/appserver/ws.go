package appserver

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
)

// maxFrame bounds one message from the server.
const maxFrame = 64 << 20

// NewWebSocket upgrades c to a WebSocket and returns the message stream the
// JSON-RPC client needs: each Write is one text frame, and each message read
// is handed back followed by a newline. `codex app-server --listen unix://…`
// speaks WebSocket (the same endpoint `codex --remote` attaches to); this is
// the smallest client of it: no extensions, no compression.
func NewWebSocket(c net.Conn) (io.Reader, io.WriteCloser, error) {
	key := make([]byte, 16)
	if _, err := rand.Read(key); err != nil {
		return nil, nil, err
	}
	k := base64.StdEncoding.EncodeToString(key)
	if _, err := fmt.Fprintf(c, "GET / HTTP/1.1\r\nHost: localhost\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: %s\r\n\r\n", k); err != nil {
		return nil, nil, err
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		return nil, nil, err
	}
	sum := sha1.Sum([]byte(k + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	if resp.StatusCode != http.StatusSwitchingProtocols || resp.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(sum[:]) {
		return nil, nil, fmt.Errorf("websocket upgrade refused: %s", resp.Status)
	}
	ws := &wsConn{c: c}
	return &wsReader{br: br, ws: ws}, ws, nil
}

type wsConn struct {
	mu sync.Mutex
	c  net.Conn
}

// frame writes one masked frame (clients must mask).
func (w *wsConn) frame(op byte, p []byte) error {
	h := []byte{0x80 | op}
	switch n := len(p); {
	case n < 126:
		h = append(h, 0x80|byte(n))
	case n < 1<<16:
		h = append(h, 0x80|126, byte(n>>8), byte(n))
	default:
		h = binary.BigEndian.AppendUint64(append(h, 0x80|127), uint64(n))
	}
	mask := make([]byte, 4)
	if _, err := rand.Read(mask); err != nil {
		return err
	}
	out := append(h, mask...)
	for i, b := range p {
		out = append(out, b^mask[i%4])
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	_, err := w.c.Write(out)
	return err
}

func (w *wsConn) Write(p []byte) (int, error) {
	if err := w.frame(0x1, bytes.TrimRight(p, "\n")); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (w *wsConn) Close() error { return w.c.Close() }

type wsReader struct {
	br  *bufio.Reader
	ws  *wsConn
	buf bytes.Buffer
}

func (r *wsReader) Read(p []byte) (int, error) {
	for r.buf.Len() == 0 {
		if err := r.message(); err != nil {
			return 0, err
		}
	}
	return r.buf.Read(p)
}

// message reads frames up to the end of one data message into r.buf; ping is
// answered, close ends the stream.
func (r *wsReader) message() error {
	var msg []byte
	for {
		var h [2]byte
		if _, err := io.ReadFull(r.br, h[:]); err != nil {
			return err
		}
		n := uint64(h[1] & 0x7f)
		switch n {
		case 126:
			var l [2]byte
			if _, err := io.ReadFull(r.br, l[:]); err != nil {
				return err
			}
			n = uint64(binary.BigEndian.Uint16(l[:]))
		case 127:
			var l [8]byte
			if _, err := io.ReadFull(r.br, l[:]); err != nil {
				return err
			}
			n = binary.BigEndian.Uint64(l[:])
		}
		if n > maxFrame || uint64(len(msg))+n > maxFrame {
			return errors.New("websocket frame too large")
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(r.br, p); err != nil {
			return err
		}
		switch op := h[0] & 0x0f; op {
		case 0x8:
			return io.EOF
		case 0x9:
			if err := r.ws.frame(0xA, p); err != nil {
				return err
			}
			continue
		case 0xA:
			continue
		}
		msg = append(msg, p...)
		if h[0]&0x80 != 0 {
			r.buf.Write(msg)
			r.buf.WriteByte('\n')
			return nil
		}
	}
}
