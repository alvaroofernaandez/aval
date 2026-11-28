package shot

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// wsServer accepts one WebSocket and hands the raw connection to serve.
func wsServer(t *testing.T, serve func(net.Conn, *bufio.ReadWriter)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Sec-WebSocket-Key")
		sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		conn, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
			base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n")
		rw.Flush()
		serve(conn, rw)
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

// serverFrame writes one unmasked frame.
func serverFrame(w io.Writer, fin bool, op byte, p []byte) {
	h := []byte{op}
	if fin {
		h[0] |= 0x80
	}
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
	w.Write(append(h, p...))
}

// readClientText reads one masked client text frame and returns its payload.
func readClientText(t *testing.T, r io.Reader) []byte {
	t.Helper()
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		t.Fatal(err)
	}
	if h[1]&0x80 == 0 {
		t.Fatal("client frame is not masked")
	}
	n := int(h[1] & 0x7f)
	switch n {
	case 126:
		var b [2]byte
		io.ReadFull(r, b[:])
		n = int(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		io.ReadFull(r, b[:])
		n = int(binary.BigEndian.Uint64(b[:]))
	}
	var mask [4]byte
	io.ReadFull(r, mask[:])
	p := make([]byte, n)
	io.ReadFull(r, p)
	for i := range p {
		p[i] ^= mask[i%4]
	}
	return p
}

func TestWS_EchoesSmallAndLargeMessages(t *testing.T) {
	url := wsServer(t, func(c net.Conn, rw *bufio.ReadWriter) {
		for i := 0; i < 3; i++ {
			p := readClientText(t, rw)
			serverFrame(c, true, 1, p)
		}
	})
	c, err := dial(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	for _, n := range []int{5, 300, 70000} {
		msg := bytes.Repeat([]byte("x"), n)
		if err := c.writeText(msg); err != nil {
			t.Fatal(err)
		}
		got, err := c.readText()
		if err != nil || !bytes.Equal(got, msg) {
			t.Fatalf("%d bytes: got %d bytes, err %v", n, len(got), err)
		}
	}
}

func TestWS_JoinsFragmentsAndAnswersPing(t *testing.T) {
	pong := make(chan []byte, 1)
	url := wsServer(t, func(c net.Conn, rw *bufio.ReadWriter) {
		serverFrame(c, false, 1, []byte("hel"))
		serverFrame(c, true, 9, []byte("p"))  // ping between the fragments
		serverFrame(c, true, 0, []byte("lo")) // continuation
		var h [2]byte
		io.ReadFull(rw, h[:])
		if h[0]&0x0f == 10 {
			var rest [5]byte
			io.ReadFull(rw, rest[:])
			pong <- []byte{rest[4] ^ rest[0]}
		}
	})
	c, err := dial(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	got, err := c.readText()
	if err != nil || string(got) != "hello" {
		t.Fatalf("got %q, err %v", got, err)
	}
	if p := <-pong; string(p) != "p" {
		t.Fatalf("pong payload %q", p)
	}
}

func TestWS_CloseFrameIsErrClosed(t *testing.T) {
	url := wsServer(t, func(c net.Conn, rw *bufio.ReadWriter) { serverFrame(c, true, 8, nil) })
	c, err := dial(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	if _, err := c.readText(); !errors.Is(err, ErrClosed) {
		t.Fatalf("err %v, want ErrClosed", err)
	}
}

func TestWS_RefusedHandshake(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	if _, err := dial(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http")); err == nil {
		t.Fatal("a server that does not upgrade was accepted")
	}
}
