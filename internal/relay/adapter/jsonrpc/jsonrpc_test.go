package jsonrpc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"
)

// wait receives from ch, failing the test instead of hanging.
func wait[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting")
		panic("unreachable")
	}
}

// within runs f, failing the test instead of hanging.
func within(t *testing.T, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { f(); close(done) }()
	wait(t, done)
}

// peer is the other end of a Conn: it reads what the Conn writes and writes
// what the Conn reads.
type peer struct {
	in  *bufio.Reader
	out io.WriteCloser
}

func pair(t *testing.T, o Options) (*Conn, *peer) {
	t.Helper()
	cr, pw := io.Pipe() // peer -> conn
	pr, cw := io.Pipe() // conn -> peer
	t.Cleanup(func() { pw.Close(); cw.Close() })
	return New(cr, cw, o), &peer{in: bufio.NewReader(pr), out: pw}
}

func (p *peer) read(t *testing.T) Message {
	t.Helper()
	var line []byte
	var err error
	within(t, func() { line, err = p.in.ReadBytes('\n') })
	if err != nil {
		t.Fatalf("peer read: %v", err)
	}
	var m Message
	if err := json.Unmarshal(line, &m); err != nil {
		t.Fatalf("peer decode %q: %v", line, err)
	}
	return m
}

func (p *peer) write(t *testing.T, s string) {
	t.Helper()
	var err error
	within(t, func() { _, err = io.WriteString(p.out, s+"\n") })
	if err != nil {
		t.Fatalf("peer write: %v", err)
	}
}

func TestConn_CallMatchesResponsesById(t *testing.T) {
	c, p := pair(t, Options{})
	type res struct{ V string }
	got := make(chan string, 2)
	for _, m := range []string{"a", "b"} {
		go func() {
			var r res
			if err := c.Call(context.Background(), m, nil, &r); err != nil {
				got <- "error: " + err.Error()
				return
			}
			got <- m + "=" + r.V
		}()
	}
	first, second := p.read(t), p.read(t)
	// answer in reverse order: each call must still get its own result
	p.write(t, `{"jsonrpc":"2.0","id":`+string(second.ID)+`,"result":{"V":"for-`+second.Method+`"}}`)
	p.write(t, `{"jsonrpc":"2.0","id":`+string(first.ID)+`,"result":{"V":"for-`+first.Method+`"}}`)
	seen := map[string]bool{wait(t, got): true, wait(t, got): true}
	if !seen["a=for-a"] || !seen["b=for-b"] {
		t.Fatalf("results = %v", seen)
	}
}

func TestConn_ErrorResponseIsAnError(t *testing.T) {
	c, p := pair(t, Options{})
	errc := make(chan error, 1)
	go func() { errc <- c.Call(context.Background(), "x", nil, nil) }()
	m := p.read(t)
	p.write(t, `{"jsonrpc":"2.0","id":`+string(m.ID)+`,"error":{"code":-32601,"message":"nope"}}`)
	var e *Error
	if err := wait(t, errc); !errors.As(err, &e) || e.Code != -32601 {
		t.Fatalf("err = %v, want *Error code -32601", err)
	}
}

func TestConn_RequestHandledWhileCallWaits(t *testing.T) {
	c, p := pair(t, Options{Request: func(method string, _ json.RawMessage) (any, error) {
		return map[string]string{"echo": method}, nil
	}})
	errc := make(chan error, 1)
	go func() { errc <- c.Call(context.Background(), "wait", nil, nil) }()
	call := p.read(t)
	p.write(t, `{"jsonrpc":"2.0","id":"p1","method":"ask"}`)
	reply := p.read(t)
	if string(reply.ID) != `"p1"` || string(reply.Result) != `{"echo":"ask"}` {
		t.Fatalf("reply = id %s result %s", reply.ID, reply.Result)
	}
	p.write(t, `{"jsonrpc":"2.0","id":`+string(call.ID)+`,"result":{}}`)
	if err := wait(t, errc); err != nil {
		t.Fatalf("call: %v", err)
	}
}

func TestConn_UnknownRequestIsMethodNotFound(t *testing.T) {
	_, p := pair(t, Options{})
	p.write(t, `{"jsonrpc":"2.0","id":7,"method":"nope"}`)
	if m := p.read(t); m.Error == nil || m.Error.Code != -32601 {
		t.Fatalf("answer = %+v, want error -32601", m)
	}
}

func TestConn_NotificationsArriveInOrder(t *testing.T) {
	got := make(chan string, 3)
	_, p := pair(t, Options{Notify: func(method string, _ json.RawMessage) { got <- method }})
	for _, m := range []string{"n1", "n2", "n3"} {
		p.write(t, `{"jsonrpc":"2.0","method":"`+m+`"}`)
	}
	if a, b, c := wait(t, got), wait(t, got), wait(t, got); a+b+c != "n1n2n3" {
		t.Fatalf("order = %s%s%s", a, b, c)
	}
}

func TestConn_PeerGoneFailsCall(t *testing.T) {
	c, p := pair(t, Options{})
	errc := make(chan error, 1)
	go func() { errc <- c.Call(context.Background(), "x", nil, nil) }()
	p.read(t)
	p.out.Close()
	if err := wait(t, errc); !errors.Is(err, ErrClosed) {
		t.Fatalf("err = %v, want ErrClosed", err)
	}
	wait(t, c.Done())
	if err := c.Notify("late", nil); !errors.Is(err, ErrClosed) {
		t.Fatalf("notify after close = %v, want ErrClosed", err)
	}
}

func TestConn_OmitVersion(t *testing.T) {
	c, p := pair(t, Options{OmitVersion: true})
	go func() { _ = c.Notify("hello", nil) }()
	if m := p.read(t); m.JSONRPC != "" || m.Method != "hello" {
		t.Fatalf("message = %+v, want no jsonrpc member", m)
	}
}

// A forwarded message keeps its bytes: <, > and & are not escaped.
func TestConn_KeepsHTMLCharacters(t *testing.T) {
	c, p := pair(t, Options{})
	go func() { _ = c.Notify("note", json.RawMessage(`{"text":"<a & b>"}`)) }()
	if got := string(p.read(t).Params); got != `{"text":"<a & b>"}` {
		t.Fatalf("params = %s, want the characters as sent", got)
	}
}

// A peer that sends its request and closes its side still gets the answer.
func TestDrain_AnswersRequestsOfAPeerThatClosed(t *testing.T) {
	release := make(chan struct{})
	c, p := pair(t, Options{Request: func(string, json.RawMessage) (any, error) {
		<-release
		return map[string]bool{"ok": true}, nil
	}})
	if _, err := io.WriteString(p.out, `{"jsonrpc":"2.0","id":1,"method":"m"}`+"\n"); err != nil {
		t.Fatal(err)
	}
	p.out.Close()
	drained := make(chan struct{})
	go func() { c.Drain(); close(drained) }()
	wait(t, c.Done())
	select {
	case <-drained:
		t.Fatal("Drain returned while a request was still being answered")
	default:
	}
	close(release)
	if m := p.read(t); string(m.ID) != "1" || string(m.Result) != `{"ok":true}` {
		t.Fatalf("answer = %+v, want the result of request 1 after the peer closed", m)
	}
	wait(t, drained)
}
