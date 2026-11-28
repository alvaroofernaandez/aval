package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Probe statuses.
const (
	StatusOK     = "ok"
	StatusNoData = "no data"
)

// Cost is what one server adds to every conversation: its instructions plus
// its tool schemas, estimated as bytes/4. It is an estimate, not the
// provider's tokenizer.
type Cost struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	Tokens int    `json:"tokens"`
	Tools  int    `json:"tools"`
}

func noData(reason string) Cost { return Cost{Status: StatusNoData, Reason: reason} }

// session is one conversation with a server: only initialize and tools/list.
type session interface {
	call(ctx context.Context, method string, params any) (json.RawMessage, error)
	notify(ctx context.Context, method string) error
	close()
}

var errNoAnswer = errors.New("no answer")

// Probe asks the server for its instructions and tool list. Whatever goes
// wrong is "no data" with a reason that carries no secret.
func Probe(ctx context.Context, s Server, timeout time.Duration) Cost {
	if s.Scope == ScopeConnector {
		return noData("connector: claude.ai loads it, aval cannot probe it")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var sess session
	var err error
	if s.def.transport() == "stdio" {
		sess, err = openStdio(s.def)
	} else {
		sess, err = openHTTP(s.def)
	}
	if err != nil {
		return noData(err.Error())
	}
	defer sess.close()

	initRes, err := sess.call(ctx, "initialize", map[string]any{
		"protocolVersion": "2025-06-18",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]string{"name": "aval", "version": "1"},
	})
	if err != nil {
		return noData(reasonOf(ctx, err))
	}
	var init struct {
		Instructions string `json:"instructions"`
	}
	_ = json.Unmarshal(initRes, &init)
	_ = sess.notify(ctx, "notifications/initialized")
	listRes, err := sess.call(ctx, "tools/list", map[string]any{})
	if err != nil {
		return noData(reasonOf(ctx, err))
	}
	var list struct {
		Tools json.RawMessage `json:"tools"`
	}
	if json.Unmarshal(listRes, &list) != nil {
		return noData("tools/list answer is not valid")
	}
	var tools []json.RawMessage
	_ = json.Unmarshal(list.Tools, &tools)
	return Cost{Status: StatusOK, Tools: len(tools), Tokens: (len(init.Instructions) + len(list.Tools) + 3) / 4}
}

func reasonOf(ctx context.Context, err error) string {
	if ctx.Err() != nil {
		return "no answer before the timeout"
	}
	if errors.Is(err, errNoAnswer) {
		return "the server closed without answering"
	}
	return "the server answered with an error"
}

type rpcResponse struct {
	ID     *int            `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct{}       `json:"error"`
}

func (r rpcResponse) result() (json.RawMessage, error) {
	if r.Error != nil {
		return nil, errors.New("rpc error")
	}
	return r.Result, nil
}

// --- stdio ------------------------------------------------------------------

type stdioSession struct {
	cmd   *exec.Cmd
	in    io.WriteCloser
	lines chan []byte
	next  int
}

func openStdio(d definition) (session, error) {
	if d.Command == "" {
		return nil, errors.New("the definition has no command")
	}
	cmd := exec.Command(d.Command, d.Args...)
	own(cmd)
	cmd.Env = os.Environ()
	for k, v := range d.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, errors.New("could not start the command")
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, errors.New("could not start the command")
	}
	if err := cmd.Start(); err != nil {
		return nil, errors.New("could not start the command")
	}
	s := &stdioSession{cmd: cmd, in: in, lines: make(chan []byte, 64)}
	go func() {
		defer close(s.lines)
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
		for sc.Scan() {
			if line := bytes.TrimSpace(sc.Bytes()); len(line) > 0 && line[0] == '{' {
				s.lines <- append([]byte(nil), line...)
			}
		}
	}()
	return s, nil
}

func (s *stdioSession) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.in.Write(append(b, '\n'))
	return err
}

func (s *stdioSession) notify(_ context.Context, method string) error {
	return s.send(map[string]any{"jsonrpc": "2.0", "method": method})
}

func (s *stdioSession) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	s.next++
	id := s.next
	if err := s.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return nil, errNoAnswer
	}
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case line, ok := <-s.lines:
			if !ok {
				return nil, errNoAnswer
			}
			var r rpcResponse
			if json.Unmarshal(line, &r) == nil && r.ID != nil && *r.ID == id {
				return r.result()
			}
		}
	}
}

func (s *stdioSession) close() {
	_ = s.in.Close()
	kill(s.cmd)
	_ = s.cmd.Wait()
}

// --- streamable HTTP ----------------------------------------------------------

type httpSession struct {
	d       definition
	client  *http.Client
	session string
	next    int
}

func openHTTP(d definition) (session, error) {
	if d.URL == "" {
		return nil, errors.New("the definition has no url")
	}
	return &httpSession{d: d, client: &http.Client{}}, nil
}

func (h *httpSession) post(ctx context.Context, body any) (*http.Response, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.d.URL, bytes.NewReader(b))
	if err != nil {
		return nil, errors.New("the url is not valid")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range h.d.Headers {
		req.Header.Set(k, v)
	}
	if h.session != "" {
		req.Header.Set("Mcp-Session-Id", h.session)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		// The error text carries the URL, which can hold a token: drop it.
		return nil, errNoAnswer
	}
	if v := resp.Header.Get("Mcp-Session-Id"); v != "" {
		h.session = v
	}
	return resp, nil
}

func (h *httpSession) notify(ctx context.Context, method string) error {
	resp, err := h.post(ctx, map[string]any{"jsonrpc": "2.0", "method": method})
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return nil
}

func (h *httpSession) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	h.next++
	id := h.next
	resp, err := h.post(ctx, map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload []byte
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			var r rpcResponse
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if json.Unmarshal([]byte(data), &r) == nil && r.ID != nil && *r.ID == id {
				payload = []byte(data)
				break
			}
		}
	} else {
		payload, _ = io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	}
	var r rpcResponse
	if json.Unmarshal(payload, &r) != nil || r.ID == nil {
		return nil, errNoAnswer
	}
	return r.result()
}

func (h *httpSession) close() { h.client.CloseIdleConnections() }

// --- many servers ---------------------------------------------------------------

// Key identifies a server across scopes and projects.
func Key(s Server) string { return s.Scope + "|" + s.Project + "|" + s.Name }

// ProbeAll probes the servers, at most parallel at a time; a slow server holds
// back only its own answer.
func ProbeAll(ctx context.Context, servers []Server, timeout time.Duration, parallel int) map[string]Cost {
	if parallel < 1 {
		parallel = 1
	}
	out := make(map[string]Cost, len(servers))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, parallel)
	for _, s := range servers {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			c := Probe(ctx, s, timeout)
			mu.Lock()
			out[Key(s)] = c
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

// --- cache ------------------------------------------------------------------------

// Cache holds probe results by definition hash, so a changed server is probed again.
type Cache struct {
	path    string
	Entries map[string]Cost `json:"entries"`
}

// LoadCache reads the cache at path; a missing or broken file is empty.
func LoadCache(path string) *Cache {
	c := &Cache{path: path, Entries: map[string]Cost{}}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, c)
		if c.Entries == nil {
			c.Entries = map[string]Cost{}
		}
	}
	return c
}

// Get returns the cached cost of the server's current definition.
func (c *Cache) Get(s Server) (Cost, bool) {
	cost, ok := c.Entries[s.Hash]
	return cost, ok && s.Hash != ""
}

// Put stores a cost; a server without a hash is not cached.
func (c *Cache) Put(s Server, cost Cost) {
	if s.Hash != "" {
		c.Entries[s.Hash] = cost
	}
}

// Save writes the cache atomically.
func (c *Cache) Save() error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, c.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
