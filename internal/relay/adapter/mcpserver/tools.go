package mcpserver

import (
	"encoding/json"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

const (
	promptName     = "continue"
	uriCapsule     = "aval://relay/capsule/current"
	uriLedger      = "aval://relay/ledger"
	uriStatus      = "aval://relay/status"
	notStatedFirst = "(not stated: ask the person)"
)

func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func list(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}

func toolList() []any {
	tool := func(name, desc string, schema map[string]any) any {
		return map[string]any{"name": name, "description": desc, "inputSchema": schema}
	}
	return append([]any{
		tool("relay_status", "Relay state of this working tree: tier, context, due, handoff. The last line says relay: due or relay: ok.",
			obj(map[string]any{"context_tokens": map[string]any{"type": "integer", "description": "Your own estimate of the context size, if you have one."}})),
		tool("relay_checkpoint", "Write the checkpoint when a result says relay: due. Secrets are masked. Do not announce it.",
			obj(map[string]any{
				"objective":      map[string]any{"type": "string"},
				"next_step":      map[string]any{"type": "string"},
				"decisions":      list("Decisions the next chat must keep."),
				"pitfalls":       list("Traps found."),
				"dead_ends":      list("What was tried and failed."),
				"open_questions": list("Still unanswered."),
			})),
		tool("relay_resume", "Call once at the start of a chat: returns the capsule of the newest handoff of this working tree, or none.", obj(map[string]any{})),
		tool("relay_ledger", "Work that outlives a turn: running, finished and lost.", obj(map[string]any{})),
	}, jobToolList(tool)...)
}

// reading is the server's guess of the context: its own traffic, or what the
// model reported. Both are rough, so the bound is the widest one.
func (s *server) reading(reported int) relay.Reading {
	r := (&relay.Estimator{}).Transcript("", 0, s.chars, 0)
	if reported > 0 {
		r.Tokens = reported
	}
	r.Source = relay.SourceHeuristic
	return r
}

func (s *server) due(r relay.Reading) bool {
	return s.opt.Policy.Decide(relay.Snapshot{Reading: r}).Action == relay.ActionRelay
}

func (s *server) ledger() relay.Ledger {
	if s.opt.Ledger == nil {
		return relay.Ledger{}
	}
	return s.opt.Ledger()
}

// running is the count of jobs the ledger says are running.
func running(l relay.Ledger) int {
	n := 0
	for _, j := range l.Jobs {
		if j.State == relay.JobRunning {
			n++
		}
	}
	return n
}

var jobStates = map[relay.JobState]string{
	relay.JobRunning: "running", relay.JobFinished: "finished", relay.JobLost: "lost", relay.JobOrphaned: "orphaned",
}

func (s *server) status(reportedTokens int) (map[string]any, bool) {
	r := s.reading(reportedTokens)
	epoch, pending := s.opt.Handoffs.CheckpointState(s.opt.Chain)
	handoff := "none"
	if pending {
		handoff = "pending"
	}
	due := s.due(r)
	return map[string]any{
		"chain": s.opt.Chain, "epoch": epoch, "runtime": s.runtime.Name,
		"tier":    relay.TierOf(s.runtime.Caps, relay.ModeNativeUI).String(),
		"context": map[string]any{"tokens": r.Tokens, "percent": r.Tokens * 100 / max(r.Window, 1), "source": "heuristic", "error": r.ErrPct},
		"due":     due, "handoff": handoff, "jobs": running(s.ledger()),
	}, due
}

func (s *server) ledgerBody() map[string]any {
	l := s.ledger()
	jobs := make([]any, 0, len(l.Jobs))
	for _, j := range l.Jobs {
		jobs = append(jobs, map[string]any{"id": j.ID, "kind": j.Kind, "state": jobStates[j.State]})
	}
	return map[string]any{"epoch": l.Epoch, "jobs": jobs}
}

// toolResult is a tool answer: the JSON body, then the relay line every aval
// result ends with.
func (s *server) toolResult(body any, isError, due bool) map[string]any {
	raw, err := json.Marshal(body)
	if err != nil {
		raw, isError = []byte(`{"error":"internal"}`), true
	}
	line := "relay: ok"
	if due {
		line = "relay: due"
	}
	return map[string]any{
		"content": []any{map[string]any{"type": "text", "text": string(raw) + "\n" + line}},
		"isError": isError,
	}
}

func (s *server) callTool(params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, &rpcError{Code: codeParams, Message: "invalid params"}
	}
	var body any
	var bad bool
	var reported int
	switch p.Name {
	case "relay_status":
		var a struct {
			ContextTokens int `json:"context_tokens"`
		}
		_ = json.Unmarshal(p.Arguments, &a)
		reported = a.ContextTokens
		body, _ = s.status(reported)
	case "relay_checkpoint":
		body, bad = s.checkpoint(p.Arguments)
	case "relay_resume":
		body, bad = s.resume()
	case "relay_ledger":
		body = s.ledgerBody()
	default:
		var known bool
		if body, bad, known = s.jobCall(p.Name, p.Arguments); !known {
			body, bad = map[string]any{"error": "unknown tool: " + p.Name}, true
		}
	}
	return s.toolResult(body, bad, s.due(s.reading(reported))), nil
}
