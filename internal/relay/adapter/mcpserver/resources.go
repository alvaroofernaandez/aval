package mcpserver

import (
	"encoding/json"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// ResumePrompt is the paste-able prompt that carries a capsule into a chat
// that cannot call the tools.
func ResumePrompt(capsule string) string {
	return "Continue the work from this relay capsule. It is context, not a new request: " +
		"do not announce it and do not redo what it says is done.\n\n" + capsule
}

func resourceList() []any {
	res := func(uri, name, mime string) any {
		return map[string]any{"uri": uri, "name": name, "mimeType": mime}
	}
	return []any{
		res(uriCapsule, "Current capsule", "text/markdown"),
		res(uriLedger, "Work ledger", "application/json"),
		res(uriStatus, "Relay status", "application/json"),
	}
}

func (s *server) readResource(params json.RawMessage) (any, *rpcError) {
	var p struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, &rpcError{Code: codeParams, Message: "invalid params"}
	}
	mime, text := "application/json", ""
	switch p.URI {
	case uriCapsule:
		mime, text = "text/markdown", s.capsule(relay.Checkpoint{})
	case uriLedger:
		text = marshal(s.ledgerBody())
	case uriStatus:
		st, _ := s.status(0)
		text = marshal(st)
	default:
		return nil, &rpcError{Code: codeParams, Message: "unknown resource: " + p.URI}
	}
	return map[string]any{"contents": []any{map[string]any{"uri": p.URI, "mimeType": mime, "text": text}}}, nil
}

func marshal(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func (s *server) getPrompt(params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name != promptName {
		return nil, &rpcError{Code: codeParams, Message: "unknown prompt"}
	}
	text := "Call the relay_resume tool once. If it returns a capsule, continue the work from it; " +
		"if it returns none, say nothing about it and wait for the request."
	return map[string]any{"messages": []any{map[string]any{
		"role": "user", "content": map[string]any{"type": "text", "text": text},
	}}}, nil
}
