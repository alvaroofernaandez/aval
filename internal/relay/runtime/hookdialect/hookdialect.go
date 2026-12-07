// Package hookdialect holds, per runtime, what aval needs to speak its relay
// protocol through that runtime's command hooks (JSON on stdin and stdout):
// the event names, the input keys, the output shape and the capability
// vector. It is pure: the hook command does the I/O. Every row is a
// documentation claim until its spike passes (Verified).
package hookdialect

import (
	"encoding/json"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// Kind is what an event means to the relay.
type Kind int

const (
	// Observe is a compaction about to run or just run.
	Observe Kind = iota + 1
	// Deliver is a point where the capsule can enter the context.
	Deliver
)

// Shape is how a runtime accepts text added to its context.
type Shape int

const (
	ShapeNone         Shape = iota // the event takes no output
	ShapeHookSpecific              // {"hookSpecificOutput":{"hookEventName":E,"additionalContext":T}}
	ShapeCamel                     // {"additionalContext":T} (Copilot sessionStart)
	ShapeSnake                     // {"additional_context":T} (Cursor sessionStart)
	ShapeFollowup                  // {"followup_message":T} (Cursor stop)
	ShapeBlock                     // {"decision":"block","reason":T} (Copilot agentStop)
	ShapePlain                     // T as plain stdout (Kiro)
	ShapeInjectSteps               // {"injectSteps":[{"text":T}]} (Antigravity; field names unverified)
)

// Event is one runtime event.
type Event struct {
	Kind  Kind
	Shape Shape
	// Source, for Deliver: the capsule is delivered when the input's source
	// is this value. Empty means it is delivered once after an observed
	// compaction.
	Source string
	// Steer, for Observe: the output steers the native summary.
	Steer bool
}

// Keys are the input field names of a runtime; the first one present wins. A
// list value yields its first string.
type Keys struct {
	Session, CWD, Transcript, Source []string
}

// Dialect is one runtime.
type Dialect struct {
	Name   string
	Caps   relay.Capabilities // the documented vector
	Format string
	Keys   Keys
	Events map[string]Event
	// Weak: aval cannot steer the summary, only re-inject after it.
	Weak bool
	// EarlyTrigger: aval can compact before the runtime's own threshold.
	EarlyTrigger bool
	// Window is the context window tokens assumed when aval sets the early
	// trigger, which is written before any session reports its own.
	Window int
	// Config is where the runtime reads its hook entries (under the home
	// directory); the zero value means aval does not install them.
	Config Config
	// Verified: the spike of this runtime passed. Until then the tier is the
	// floor (a failed or missing spike downgrades, #69).
	Verified bool
}

// Capabilities is the vector the tier is computed from: the documented one
// once verified, the steer probe failed before.
func (d Dialect) Capabilities() relay.Capabilities {
	if d.Verified {
		return d.Caps
	}
	return relay.Degrade(d.Caps, relay.ProbeSteer)
}

// Tier is the delivery tier of d in a native UI.
func (d Dialect) Tier() relay.Tier { return relay.TierOf(d.Capabilities(), relay.ModeNativeUI) }

// All is every runtime with a dialect, by name.
var All = map[string]Dialect{
	"codex": {
		Name: "codex", Format: "codex", Weak: true, Verified: true, // spike C1 passed on 0.155.1 (#323)
		EarlyTrigger: true, Window: 258_400, // model_auto_compact_token_limit moves the compaction; 258400 is the default model's info.model_context_window
		Caps: relay.Capabilities{Compaction: relay.CompactionSteer, Inject: true, MCP: true, Rules: true},
		Keys: Keys{Session: []string{"session_id"}, CWD: []string{"cwd"}, Transcript: []string{"transcript_path"}, Source: []string{"source"}},
		Events: map[string]Event{
			"PreCompact":   {Kind: Observe},
			"PostCompact":  {Kind: Observe},
			"SessionStart": {Kind: Deliver, Shape: ShapeHookSpecific, Source: "compact"},
		},
	},
	"qwen": {
		Name: "qwen", Format: "generic",
		Caps: relay.Capabilities{Compaction: relay.CompactionSteer, Inject: true, MCP: true, Rules: true},
		Keys: Keys{Session: []string{"session_id"}, CWD: []string{"cwd"}, Transcript: []string{"transcript_path"}, Source: []string{"source"}},
		Events: map[string]Event{
			"PreCompact":   {Kind: Observe, Shape: ShapeHookSpecific, Steer: true},
			"SessionStart": {Kind: Deliver, Shape: ShapeHookSpecific, Source: "compact"},
		},
	},
}

// weakCaps is the vector of a runtime that lets aval observe a compaction and
// inject afterwards, taken to steer until its spike says otherwise.
var weakCaps = relay.Capabilities{Compaction: relay.CompactionSteer, Inject: true, MCP: true, Rules: true}

func init() {
	generic := Keys{Session: []string{"session_id", "conversation_id", "sessionId"}, CWD: []string{"cwd", "workspace_roots"}, Transcript: []string{"transcript_path", "transcriptPath"}, Source: []string{"source"}}
	All["cursor"] = Dialect{Name: "cursor", Format: "generic", Weak: true, Caps: weakCaps, Keys: generic,
		Events: map[string]Event{
			"preCompact": {Kind: Observe},
			"stop":       {Kind: Deliver, Shape: ShapeFollowup},
		}}
	All["copilot"] = Dialect{Name: "copilot", Format: "generic", Weak: true, Caps: weakCaps, Keys: generic,
		Events: map[string]Event{
			"preCompact":   {Kind: Observe},
			"sessionStart": {Kind: Deliver, Shape: ShapeCamel},
			"agentStop":    {Kind: Deliver, Shape: ShapeBlock},
		}}
	All["gemini"] = Dialect{Name: "gemini", Format: "generic", Weak: true, Caps: weakCaps, Keys: generic,
		Events: map[string]Event{
			"PreCompress": {Kind: Observe},
			"BeforeAgent": {Kind: Deliver, Shape: ShapeHookSpecific},
		}}
}

func init() {
	generic := Keys{Session: []string{"session_id", "sessionId"}, CWD: []string{"cwd"}, Transcript: []string{"transcript_path", "transcriptPath"}, Source: []string{"source"}}
	row := func(name string, shape Shape, observe, deliver string) Dialect {
		return Dialect{Name: name, Format: "generic", Weak: true, Caps: weakCaps, Keys: generic,
			Events: map[string]Event{observe: {Kind: Observe}, deliver: {Kind: Deliver, Shape: shape}}}
	}
	// Event names below are the runtimes' documented or presumed ones; none is
	// verified. Kimi's compaction payloads are undocumented and Trae has no
	// official hook documentation.
	All["kimi"] = row("kimi", ShapeHookSpecific, "PreCompact", "UserPromptSubmit")
	All["windsurf"] = row("windsurf", ShapeHookSpecific, "pre_compact", "pre_user_prompt")
	All["antigravity"] = row("antigravity", ShapeInjectSteps, "preCompact", "beforeModel")
	All["kiro"] = row("kiro", ShapePlain, "preCompact", "userPromptSubmit")
	All["trae"] = row("trae", ShapeHookSpecific, "PreCompact", "UserPromptSubmit")
}

// Input is a hook payload read through a dialect's keys.
type Input struct {
	Session, CWD, Transcript, Source string
}

// Decode reads a hook payload; a payload that is not a JSON object is an error.
func Decode(d Dialect, raw []byte) (Input, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return Input{}, err
	}
	pick := func(keys []string) string {
		for _, k := range keys {
			switch v := m[k].(type) {
			case string:
				if v != "" {
					return v
				}
			case []any:
				if len(v) > 0 {
					if s, ok := v[0].(string); ok && s != "" {
						return s
					}
				}
			}
		}
		return ""
	}
	return Input{pick(d.Keys.Session), pick(d.Keys.CWD), pick(d.Keys.Transcript), pick(d.Keys.Source)}, nil
}

// Encode writes text in the shape ev takes, for the runtime event name.
func Encode(event string, ev Event, text string) []byte {
	var v any
	switch ev.Shape {
	case ShapeHookSpecific:
		v = map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": event, "additionalContext": text}}
	case ShapeCamel:
		v = map[string]string{"additionalContext": text}
	case ShapeSnake:
		v = map[string]string{"additional_context": text}
	case ShapeFollowup:
		v = map[string]string{"followup_message": text}
	case ShapeBlock:
		v = map[string]string{"decision": "block", "reason": text}
	case ShapePlain:
		return []byte(text + "\n")
	case ShapeInjectSteps:
		v = map[string]any{"injectSteps": []map[string]string{{"text": text}}}
	default:
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return append(b, '\n')
}
