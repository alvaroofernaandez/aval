package shot

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"testing"
)

func TestClient_CallMatchesResponseByIDAndSkipsEvents(t *testing.T) {
	url := wsServer(t, func(c net.Conn, rw *bufio.ReadWriter) {
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.Unmarshal(readClientText(t, rw), &req)
		serverFrame(c, true, 1, []byte(`{"method":"Page.frameNavigated","params":{}}`))
		serverFrame(c, true, 1, []byte(`{"id":999,"result":{"stale":true}}`))
		serverFrame(c, true, 1, []byte(`{"id":`+itoa(req.ID)+`,"result":{"echo":"`+req.Method+`"}}`))
	})
	ws, err := dial(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.close()
	got, err := newClient(ws).call(context.Background(), "Page.enable", nil)
	if err != nil || string(got) != `{"echo":"Page.enable"}` {
		t.Fatalf("got %s, err %v", got, err)
	}
}

func TestClient_ProtocolErrorIsReturned(t *testing.T) {
	url := wsServer(t, func(c net.Conn, rw *bufio.ReadWriter) {
		var req struct {
			ID int `json:"id"`
		}
		_ = json.Unmarshal(readClientText(t, rw), &req)
		serverFrame(c, true, 1, []byte(`{"id":`+itoa(req.ID)+`,"error":{"code":-32601,"message":"not found"}}`))
	})
	ws, _ := dial(context.Background(), url)
	defer ws.close()
	_, err := newClient(ws).call(context.Background(), "Nope.nope", nil)
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err %v, want the protocol message", err)
	}
}

func TestClient_CancelledContextStopsTheCall(t *testing.T) {
	url := wsServer(t, func(c net.Conn, rw *bufio.ReadWriter) { readClientText(t, rw); select {} })
	ws, _ := dial(context.Background(), url)
	defer ws.close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := newClient(ws).call(ctx, "Page.enable", nil); err == nil {
		t.Fatal("a cancelled call returned no error")
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
