// Package acp is the relay's Agent Client Protocol side (T2): a headless
// driver that swaps the agent's session for a new one that starts from the
// capsule, and a proxy that does the same behind an editor.
package acp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// exactErrPct is the bound of a reading the agent reports itself, as the
// relay core takes an exact source.
const exactErrPct = 0.02

// update is the part of a session/update `update` object the relay reads.
type update struct {
	SessionUpdate string          `json:"sessionUpdate"`
	Content       json.RawMessage `json:"content"`
	RawInput      json.RawMessage `json:"rawInput"`
	RawOutput     json.RawMessage `json:"rawOutput"`
	Kind          string          `json:"kind"`
	Used          int             `json:"used"`
	Size          int             `json:"size"`
	Locations     []struct {
		Path string `json:"path"`
	} `json:"locations"`
}

// tracker follows the session/update stream of one agent: how full the
// context is, which files were edited, what the agent last said.
type tracker struct {
	est      relay.Estimator
	runtime  string
	used     int  // tokens in context, from the last usage_update
	size     int  // the context window
	floor    int  // the first usage_update of the session
	exact    bool // a usage_update was seen in this session
	chars    int  // characters of the stream since the session began
	edited   []string
	pending  strings.Builder // the agent message being streamed
	messages []string
	calls    int // tool calls so far, across sessions: the relay's turn count
}

func newTracker(runtime string) *tracker { return &tracker{runtime: runtime} }

// observe reads one `update` object of a session/update notification.
func (t *tracker) observe(raw json.RawMessage) {
	var u update
	if json.Unmarshal(raw, &u) != nil {
		return
	}
	if u.SessionUpdate == "agent_message_chunk" {
		var c struct{ Text string }
		_ = json.Unmarshal(u.Content, &c)
		t.pending.WriteString(c.Text)
		t.chars += len(c.Text)
		return
	}
	t.flush()
	switch u.SessionUpdate {
	case "usage_update":
		if !t.exact {
			t.floor = u.Used
		}
		t.exact, t.used, t.size = true, u.Used, u.Size
	case "tool_call", "tool_call_update":
		if u.SessionUpdate == "tool_call" {
			t.calls++
		}
		t.chars += len(u.Content) + len(u.RawInput) + len(u.RawOutput)
		if u.Kind == "edit" {
			for _, l := range u.Locations {
				t.edited = slices.DeleteFunc(t.edited, func(p string) bool { return p == l.Path })
				t.edited = append(t.edited, l.Path)
			}
		}
	}
}

// flush closes the message being streamed.
func (t *tracker) flush() {
	if t.pending.Len() > 0 {
		t.messages = append(t.messages, t.pending.String())
		t.pending.Reset()
	}
}

// addPrompt counts a prompt sent to the agent.
func (t *tracker) addPrompt(text string) { t.chars += len(text) }

// reading is the context measure: the agent's own when it sends usage_update,
// else an estimate from the characters seen.
func (t *tracker) reading() relay.Reading {
	if t.exact {
		return relay.Reading{Tokens: t.used, Window: t.size, ErrPct: exactErrPct, FloorTokens: t.floor, Source: relay.SourceExact}
	}
	return t.est.Transcript(t.runtime, 0, t.chars, t.size)
}

// files are the edited files, newest first.
func (t *tracker) files() []string {
	out := slices.Clone(t.edited)
	slices.Reverse(out)
	return out
}

// tail is the latest agent messages, oldest first, within budget tokens.
func (t *tracker) tail(budget int) []string {
	t.flush()
	msgs := make([]relay.Message, len(t.messages))
	for i, m := range t.messages {
		msgs[i] = relay.Message{Handle: strconv.Itoa(i), Role: relay.RoleAssistant, Tokens: int(float64(len(m))/1.75 + 1)}
	}
	var out []string
	for _, h := range relay.SelectTail(msgs, budget) {
		i, _ := strconv.Atoi(h)
		out = append(out, t.messages[i])
	}
	return out
}

// fingerprint identifies the progress made: the edited files and the last
// thing the agent said. Equal at two relays means nothing moved in between.
func (t *tracker) fingerprint() string {
	t.flush()
	last := ""
	if n := len(t.messages); n > 0 {
		last = t.messages[n-1]
	}
	sum := sha256.Sum256([]byte(strings.Join(t.edited, "\n") + "\x00" + last))
	return hex.EncodeToString(sum[:8])
}

// restart forgets the old session's size: the next session starts fresh.
func (t *tracker) restart() {
	t.flush()
	t.used, t.size, t.floor, t.exact, t.chars = 0, 0, 0, false, 0
	t.messages = nil
}
