package shot

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
)

// ErrClosed is a connection the peer closed.
var ErrClosed = errors.New("websocket closed")

// maxMessage bounds one message; a full-page PNG in base64 stays far below it.
const maxMessage = 256 << 20

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// conn is a client WebSocket carrying text messages. Only what the DevTools
// protocol needs: text frames, fragmentation, ping and close. One reader and
// one writer at a time.
type conn struct {
	c  net.Conn
	r  *bufio.Reader
	mu sync.Mutex // serialises writes (the pong answer shares the socket)
}

// dial opens a WebSocket to a ws:// URL.
func dial(ctx context.Context, rawURL string) (*conn, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "ws" {
		return nil, fmt.Errorf("websocket: %q is not a ws:// URL", rawURL)
	}
	var d net.Dialer
	nc, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = nc.SetDeadline(dl)
	}
	var nonce [16]byte
	_, _ = rand.Read(nonce[:])
	key := base64.StdEncoding.EncodeToString(nonce[:])
	req := "GET " + u.RequestURI() + " HTTP/1.1\r\nHost: " + u.Host +
		"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: " + key + "\r\n\r\n"
	if _, err := io.WriteString(nc, req); err != nil {
		nc.Close()
		return nil, err
	}
	br := bufio.NewReader(nc)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		nc.Close()
		return nil, err
	}
	sum := sha1.Sum([]byte(key + wsGUID))
	if resp.StatusCode != http.StatusSwitchingProtocols || resp.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(sum[:]) {
		nc.Close()
		return nil, fmt.Errorf("websocket: handshake refused (%s)", resp.Status)
	}
	_ = nc.SetDeadline(zeroTime)
	return &conn{c: nc, r: br}, nil
}

func (c *conn) writeText(b []byte) error { return c.writeFrame(1, b) }

func (c *conn) writeFrame(op byte, p []byte) error {
	h := []byte{0x80 | op}
	switch {
	case len(p) < 126:
		h = append(h, 0x80|byte(len(p)))
	case len(p) < 1<<16:
		h = append(h, 0x80|126, 0, 0)
		binary.BigEndian.PutUint16(h[2:], uint16(len(p)))
	default:
		h = append(h, 0x80|127, 0, 0, 0, 0, 0, 0, 0, 0)
		binary.BigEndian.PutUint64(h[2:], uint64(len(p)))
	}
	var mask [4]byte
	_, _ = rand.Read(mask[:])
	h = append(h, mask[:]...)
	body := make([]byte, len(p))
	for i := range p {
		body[i] = p[i] ^ mask[i%4]
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err := c.c.Write(append(h, body...))
	return err
}

// readText returns the next whole text message, answering pings on the way.
func (c *conn) readText() ([]byte, error) {
	var msg []byte
	for {
		fin, op, p, err := c.readFrame()
		if err != nil {
			return nil, err
		}
		switch op {
		case 8:
			return nil, ErrClosed
		case 9:
			if err := c.writeFrame(10, p); err != nil {
				return nil, err
			}
		case 10:
		case 0, 1, 2:
			msg = append(msg, p...)
			if len(msg) > maxMessage {
				return nil, errors.New("websocket: message too large")
			}
			if fin {
				return msg, nil
			}
		}
	}
}

func (c *conn) readFrame() (fin bool, op byte, p []byte, err error) {
	var h [2]byte
	if _, err = io.ReadFull(c.r, h[:]); err != nil {
		return false, 0, nil, err
	}
	n := uint64(h[1] & 0x7f)
	switch n {
	case 126:
		var b [2]byte
		if _, err = io.ReadFull(c.r, b[:]); err != nil {
			return false, 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err = io.ReadFull(c.r, b[:]); err != nil {
			return false, 0, nil, err
		}
		n = binary.BigEndian.Uint64(b[:])
	}
	if n > maxMessage {
		return false, 0, nil, errors.New("websocket: frame too large")
	}
	p = make([]byte, n)
	if _, err = io.ReadFull(c.r, p); err != nil {
		return false, 0, nil, err
	}
	return h[0]&0x80 != 0, h[0] & 0x0f, p, nil
}

func (c *conn) close() error {
	_ = c.writeFrame(8, nil)
	return c.c.Close()
}
