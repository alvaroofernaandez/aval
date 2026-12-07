package appserver

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

// wsServer accepts the upgrade on c, then calls serve with the buffered reader
// and the conn.
func wsServer(t *testing.T, c net.Conn, serve func(*bufio.Reader, net.Conn)) {
	t.Helper()
	go func() {
		defer c.Close()
		br := bufio.NewReader(c)
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		sum := sha1.Sum([]byte(req.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Accept: "+base64.StdEncoding.EncodeToString(sum[:])+"\r\n\r\n")
		serve(br, c)
	}()
}

// readFrame reads one client frame: opcode and unmasked payload.
func readFrame(t *testing.T, br *bufio.Reader) (byte, []byte) {
	t.Helper()
	var h [2]byte
	if _, err := io.ReadFull(br, h[:]); err != nil {
		t.Fatalf("frame header: %v", err)
	}
	if h[1]&0x80 == 0 {
		t.Errorf("client frame is not masked")
	}
	n := int(h[1] & 0x7f)
	if n == 126 {
		var l [2]byte
		io.ReadFull(br, l[:])
		n = int(binary.BigEndian.Uint16(l[:]))
	}
	var key [4]byte
	io.ReadFull(br, key[:])
	p := make([]byte, n)
	io.ReadFull(br, p)
	for i := range p {
		p[i] ^= key[i%4]
	}
	return h[0] & 0x0f, p
}

func TestAppServer_WebSocketCarriesOneJSONMessagePerFrame(t *testing.T) {
	cs, ss := net.Pipe()
	got := make(chan string, 1)
	long := `{"id":1,"pad":"` + strings.Repeat("x", 300) + `"}`
	wsServer(t, ss, func(br *bufio.Reader, c net.Conn) {
		op, p := readFrame(t, br)
		got <- string(append([]byte{op}, p...))
		// Answer in two fragments, split inside the JSON, then a ping.
		c.Write([]byte{0x01, 0x05, '{', '"', 'i', 'd', '"'})
		c.Write([]byte{0x80, 0x04, ':', '7', '}', ' '})
	})
	r, w, err := NewWebSocket(cs)
	if err != nil {
		t.Fatalf("handshake: %v", err)
	}
	defer w.Close()
	if _, err := w.Write([]byte(long + "\n")); err != nil {
		t.Fatal(err)
	}
	if g := <-got; g != "\x01"+long {
		t.Fatalf("server got op+payload %q, want a text frame of the message", g[:20])
	}
	buf := make([]byte, 64)
	n, _ := io.ReadAtLeast(r, buf, 8)
	if want := `{"id":7} `; !bytes.Contains(buf[:n], []byte(`{"id":7}`)) {
		t.Fatalf("read %q, want the reassembled message %q", buf[:n], want)
	}
}

func TestAppServer_WebSocketRefusesAFailedUpgrade(t *testing.T) {
	cs, ss := net.Pipe()
	go func() {
		defer ss.Close()
		http.ReadRequest(bufio.NewReader(ss))
		io.WriteString(ss, "HTTP/1.1 400 Bad Request\r\n\r\n")
	}()
	if _, _, err := NewWebSocket(cs); err == nil {
		t.Fatal("handshake succeeded on a 400")
	}
}
