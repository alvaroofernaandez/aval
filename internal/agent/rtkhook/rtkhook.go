// Package rtkhook is the Claude Code PreToolUse hook that rewrites Bash
// commands through `rtk rewrite` for token savings. All rewrite logic lives in
// rtk (its registry is the single source of truth); this only speaks the hook
// protocol. It is the one hook that rewrites Bash, so it also applies the
// secrets wrap (see Run).
//
// Exit code protocol of `rtk rewrite`:
//
//	0 + stdout  rewrite found, no deny/ask rule matched: auto-allow
//	1           no RTK equivalent: pass through unchanged
//	2           deny rule matched: pass through (Claude Code's native deny handles it)
//	3 + stdout  ask rule matched: rewrite but let Claude Code prompt the user
//
// The hook never fails the tool call: every problem is a silent pass-through
// (a warning on stderr when rtk itself is unusable).
package rtkhook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Rtk is the part of the rtk binary the hook needs. contextport.OutputFilter
// satisfies it, and cmd/aval hands the hook the adapter that port selects.
type Rtk interface {
	Available() bool
	Rewrite(cmd string) (rewritten string, exitCode int)
}

// Run reads a PreToolUse payload on in and writes the hook decision to out.
//
// wrap, when not nil, is asked first with the payload's cwd and the command: a
// command it wraps (aval secrets exec, ADR 0013) is written with no decision
// and rtk is not consulted, so the two rewrites share one hook output and
// never race on updatedInput. A nil r never asks rtk: the secrets-only hook.
func Run(in io.Reader, out, errw io.Writer, r Rtk, wrap func(cwd, cmd string) (string, bool)) {
	raw, err := io.ReadAll(in)
	if err != nil {
		return
	}
	var payload struct {
		Cwd       string          `json:"cwd"`
		ToolInput json.RawMessage `json:"tool_input"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return
	}
	keys, vals, ok := orderedObject(payload.ToolInput)
	if !ok {
		return
	}
	cmdIdx := -1
	for i, k := range keys {
		if k == "command" {
			cmdIdx = i
		}
	}
	var cmd string
	if cmdIdx < 0 || json.Unmarshal(vals[cmdIdx], &cmd) != nil || cmd == "" {
		return
	}
	rewritten, code := "", 0
	if w, ok := wrapCmd(wrap, payload.Cwd, cmd); ok {
		rewritten, code = w, 3 // rewrite, no decision: normal permissions apply
	} else if rewritten, code, ok = rtkRewrite(r, errw, cmd); !ok {
		return
	}
	switch code {
	case 0:
		if rewritten == cmd {
			return // already using rtk
		}
	case 3: // ask: rewrite, but omit the decision so Claude Code prompts
	default:
		return
	}

	var nb bytes.Buffer
	ne := json.NewEncoder(&nb)
	ne.SetEscapeHTML(false)
	_ = ne.Encode(rewritten)
	vals[cmdIdx] = bytes.TrimRight(nb.Bytes(), "\n")
	updated := ordered{keys: keys, vals: vals}

	type specific struct {
		HookEventName            string  `json:"hookEventName"`
		PermissionDecision       string  `json:"permissionDecision,omitempty"`
		PermissionDecisionReason string  `json:"permissionDecisionReason,omitempty"`
		UpdatedInput             ordered `json:"updatedInput"`
	}
	s := specific{HookEventName: "PreToolUse", UpdatedInput: updated}
	if code == 0 {
		s.PermissionDecision, s.PermissionDecisionReason = "allow", "RTK auto-rewrite"
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ") // jq's layout
	_ = enc.Encode(struct {
		HookSpecificOutput specific `json:"hookSpecificOutput"`
	}{s})
}

func wrapCmd(wrap func(cwd, cmd string) (string, bool), cwd, cmd string) (string, bool) {
	if wrap == nil {
		return "", false
	}
	return wrap(cwd, cmd)
}

// rtkRewrite asks rtk for its rewrite; ok is false when rtk is unusable.
func rtkRewrite(r Rtk, errw io.Writer, cmd string) (string, int, bool) {
	if r == nil {
		return "", 0, false // the secrets-only hook: rtk is never asked
	}
	if !r.Available() {
		fmt.Fprintln(errw, "[rtk] WARNING: rtk is not installed or not in PATH. Hook cannot rewrite commands. Install: https://github.com/rtk-ai/rtk#installation")
		return "", 0, false
	}
	// No version probe: it is a second process on the hot path. An rtk too old
	// for `rewrite` exits non-zero or prints nothing, which is passthrough.
	rewritten, code := r.Rewrite(cmd)
	rewritten = strings.TrimRight(rewritten, "\n") // $(...) semantics of the shell hook
	if (code == 0 || code == 3) && strings.TrimSpace(rewritten) == "" {
		return "", 0, false // not a usable rewrite
	}
	return rewritten, code, true
}

// ordered is a JSON object that keeps the key order it was read with, so the
// rewritten tool_input differs from the original only in .command.
type ordered struct {
	keys []string
	vals []json.RawMessage
}

func (o ordered) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		b.Write(o.vals[i])
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func orderedObject(raw json.RawMessage) (keys []string, vals []json.RawMessage, ok bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, nil, false
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, nil, false
		}
		k, isStr := kt.(string)
		var v json.RawMessage
		if !isStr || dec.Decode(&v) != nil {
			return nil, nil, false
		}
		dup := false
		for i := range keys { // jq keeps the last duplicate, in the first position
			if keys[i] == k {
				vals[i], dup = v, true
			}
		}
		if !dup {
			keys, vals = append(keys, k), append(vals, v)
		}
	}
	return keys, vals, true
}
