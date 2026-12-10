package pty

import (
	"encoding/base64"
	"strings"
)

// State is an agent state reported with OSC 7501.
type State string

const (
	Working State = "working"
	Blocked State = "blocked"
	Done    State = "done"
	Idle    State = "idle"
	Error   State = "error"
	Clear   State = "clear"
)

// Report is one OSC 7501 report: the state and the optional fields the
// program sent with it.
type Report struct {
	State State
	App   string // the program, "claude-code"
	Kind  string // why it is blocked: permission, question or auth
	Msg   string // what it asks, decoded from base64
	Title string
}

// oscParser finds OSC 7501 agent-state reports in a PTY output stream:
// ESC ] 7501 ; state=<state>[:key=value...] terminated by BEL or ESC \, as
// Claude Code sends it (verified against a real capture, see the report in
// docs/decisions). A sequence may be split across Feed calls. The zero value is ready to use.
type oscParser struct {
	mode    oscMode
	payload []byte
	tooLong bool
	queries int // capability queries seen since the last takeQueries
}

type oscMode uint8

const (
	ground oscMode = iota
	escape         // saw ESC
	osc            // inside ESC ], collecting the payload
	oscEsc         // saw ESC inside the payload: ST or a new escape
)

// maxOSCPayload bounds the bytes kept per sequence; longer ones are dropped.
// Claude Code base64-encodes msg up to 2048 bytes, so the bound leaves room.
const maxOSCPayload = 4096

// Feed scans p and returns the states reported in it, in order.
func (o *oscParser) Feed(p []byte) []Report {
	var out []Report
	for _, b := range p {
		switch o.mode {
		case ground:
			if b == 0x1b {
				o.mode = escape
			}
		case escape:
			o.mode = ground
			if b == ']' {
				o.mode, o.payload, o.tooLong = osc, o.payload[:0], false
			} else if b == 0x1b {
				o.mode = escape
			}
		case osc:
			switch {
			case b == '\a':
				out = o.finish(out)
			case b == 0x1b:
				o.mode = oscEsc
			case len(o.payload) < maxOSCPayload:
				o.payload = append(o.payload, b)
			default:
				o.tooLong = true
			}
		case oscEsc:
			if b == '\\' {
				out = o.finish(out)
				continue
			}
			o.mode = escape // not ST: the ESC starts a new sequence
			out = append(out, o.Feed([]byte{b})...)
		}
	}
	return out
}

func (o *oscParser) finish(out []Report) []Report {
	o.mode = ground
	if o.tooLong {
		return out
	}
	rest, ok := strings.CutPrefix(string(o.payload), "7501;")
	if !ok {
		return out
	}
	if rest == "?" {
		o.queries++
		return out
	}
	var r Report
	for _, f := range strings.Split(rest, ":") {
		k, v, _ := strings.Cut(f, "=")
		switch k {
		case "state":
			r.State = State(v)
		case "app":
			r.App = v
		case "kind":
			r.Kind = v
		case "title":
			r.Title = v
		case "msg":
			if b, err := base64.StdEncoding.DecodeString(v); err == nil {
				r.Msg = strings.ToValidUTF8(string(b), "\uFFFD")
			}
		}
	}
	switch r.State {
	case Working, Blocked, Done, Idle, Error, Clear:
		return append(out, r)
	}
	return out
}

// takeQueries returns how many "ESC ] 7501 ; ?" capability queries Feed saw
// since the last call.
func (o *oscParser) takeQueries() int {
	n := o.queries
	o.queries = 0
	return n
}

// capabilityReply answers the query a program sends to learn whether its
// terminal understands OSC 7501. Source: Claude Code 2.1.337 sends
// "ESC ] 7501 ; ?" and reports only after a reply starting "7501;?", and
// Herdr answers with exactly this state and kind list.
const capabilityReply = "\x1b]7501;?:states=idle,working,done,blocked,error:kinds=permission,question,auth\x1b\\"
