package pty

import "strings"

// State is an agent state reported with OSC 7501.
type State string

const (
	Working State = "working"
	Blocked State = "blocked"
	Done    State = "done"
	Idle    State = "idle"
)

// oscParser finds OSC 7501 agent-state reports in a PTY output stream:
// ESC ] 7501 ; <state> terminated by BEL or ESC \. A sequence may be split
// across Feed calls. The zero value is ready to use.
type oscParser struct {
	mode    oscMode
	payload []byte
	tooLong bool
}

type oscMode uint8

const (
	ground oscMode = iota
	escape         // saw ESC
	osc            // inside ESC ], collecting the payload
	oscEsc         // saw ESC inside the payload: ST or a new escape
)

// maxOSCPayload bounds the bytes kept per sequence; longer ones are dropped.
const maxOSCPayload = 64

// Feed scans p and returns the states reported in it, in order.
func (o *oscParser) Feed(p []byte) []State {
	var out []State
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

func (o *oscParser) finish(out []State) []State {
	o.mode = ground
	if o.tooLong {
		return out
	}
	rest, ok := strings.CutPrefix(string(o.payload), "7501;")
	if !ok {
		return out
	}
	switch s := State(rest); s {
	case Working, Blocked, Done, Idle:
		return append(out, s)
	}
	return out
}
