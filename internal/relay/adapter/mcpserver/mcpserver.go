// Package mcpserver is the universal floor of the relay: a stdio MCP server
// (newline-delimited JSON-RPC, the 2025-06-18 subset a client needs for
// tools, resources and prompts) that gives any runtime that loads it tier T3.
// It is hand-rolled: the subset is small and the dependency budget is not
// spent on it.
package mcpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// Handoffs is where checkpoints wait for the next chat of a chain.
type Handoffs interface {
	PutCheckpoint(chain, text string, at time.Time) (epoch int, err error)
	CheckpointState(chain string) (epoch int, pending bool)
	AdoptCheckpoint(chain, adopter string) (h relay.Handoff, adoptedBy string, found bool, err error)
}

// Runtime is what aval knows about the client that started the server.
type Runtime struct {
	Name string
	Caps relay.Capabilities
}

// JobStatus is one durable job as the job tools report it.
type JobStatus struct {
	ID      string `json:"id"`
	State   string `json:"state"` // running, finished or lost
	Exit    *int   `json:"exit_code"`
	Command string `json:"command"`
}

// Jobs is the durable jobs the job tools drive (aval job).
type Jobs interface {
	Run(argv []string) (id string, err error)
	Status(id string) (JobStatus, error)
	// Tail returns the output chain has not read yet.
	Tail(id, chain string) (string, error)
	Kill(id string) error
	List() ([]JobStatus, error)
}

// Options is everything the server needs from its caller.
type Options struct {
	Handoffs Handoffs
	Jobs     Jobs   // nil: the job tools answer that jobs are unavailable
	Chain    string // the chain of the working tree
	Adopter  string // names this server to Handoffs
	Policy   relay.Policy
	Now      func() time.Time
	// Facts is the capsule's repository facts; the checkpoint adds its own.
	Facts func() relay.Capsule
	// Ledger is the work register, reconciled; nil means no work is tracked.
	Ledger func() relay.Ledger
	// Notify shows the person that a new chat is due; nil shows nothing.
	Notify func(text string)
	// Identify maps the client's name (MCP initialize clientInfo) to its
	// profile. Nil, or a false answer, gives the generic profile: T3 with MCP,
	// which a running server always has. This is where #68 to #70 plug in.
	Identify func(clientName string) (Runtime, bool)
}

const (
	protocolVersion = "2025-06-18"
	maxLine         = 8 << 20 // one JSON-RPC message
)

// JSON-RPC error codes.
const (
	codeParse    = -32700
	codeMethod   = -32601
	codeParams   = -32602
	codeInternal = -32603
)

type request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type server struct {
	opt     Options
	client  string
	runtime Runtime
	chars   int // bytes exchanged since the last checkpoint: the context guess
}

// Serve answers the client on in and out until in ends or ctx is done.
func Serve(ctx context.Context, in io.Reader, out io.Writer, opt Options) error {
	s := &server{opt: opt}
	s.runtime = s.identify("")
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	enc := bufio.NewWriter(out)
	for sc.Scan() && ctx.Err() == nil {
		line := sc.Bytes()
		s.chars += len(line)
		resp, ok := s.handle(line)
		if !ok {
			continue
		}
		raw, err := json.Marshal(resp)
		if err != nil {
			return err
		}
		s.chars += len(raw)
		if _, err := enc.Write(append(raw, '\n')); err != nil {
			return err
		}
		if err := enc.Flush(); err != nil {
			return err
		}
	}
	return sc.Err()
}

// handle answers one message; ok is false for a notification.
func (s *server) handle(line []byte) (response, bool) {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return fail(json.RawMessage("null"), codeParse, "parse error"), true
	}
	if len(req.ID) == 0 { // a notification: nothing is sent back
		return response{}, false
	}
	result, err := s.dispatch(req)
	if err != nil {
		return fail(req.ID, err.Code, err.Message), true
	}
	return response{JSONRPC: "2.0", ID: req.ID, Result: result}, true
}

func fail(id json.RawMessage, code int, msg string) response {
	return response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}}
}

func (s *server) dispatch(req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
			ClientInfo      struct {
				Name string `json:"name"`
			} `json:"clientInfo"`
		}
		_ = json.Unmarshal(req.Params, &p)
		s.client = p.ClientInfo.Name
		s.runtime = s.identify(s.client)
		version := protocolVersion
		if p.ProtocolVersion != "" {
			version = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}, "resources": map[string]any{}, "prompts": map[string]any{}},
			"serverInfo":      map[string]any{"name": "aval-relay", "version": "1"},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": toolList()}, nil
	case "tools/call":
		return s.callTool(req.Params)
	case "resources/list":
		return map[string]any{"resources": resourceList()}, nil
	case "resources/read":
		return s.readResource(req.Params)
	case "prompts/list":
		return map[string]any{"prompts": []any{map[string]any{
			"name": promptName, "description": "Continue the work from the relay capsule of this working tree.",
		}}}, nil
	case "prompts/get":
		return s.getPrompt(req.Params)
	}
	return nil, &rpcError{Code: codeMethod, Message: "method not found: " + req.Method}
}

// identify is the profile of the client: the caller's, else the generic one.
func (s *server) identify(name string) Runtime {
	if s.opt.Identify != nil {
		if rt, ok := s.opt.Identify(name); ok {
			return rt
		}
	}
	if name == "" {
		name = "unknown"
	}
	return Runtime{Name: name, Caps: relay.Generic(true)}
}

func (s *server) now() time.Time {
	if s.opt.Now != nil {
		return s.opt.Now()
	}
	return time.Now()
}
