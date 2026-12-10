package pty

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestOSCParserReportsAgentStates(t *testing.T) {
	const esc, bel, st = "\x1b", "\a", "\x1b\\"
	cases := []struct {
		name   string
		chunks []string
		want   []State
	}{
		{"BEL terminator", []string{esc + "]7501;state=working" + bel}, []State{Working}},
		{"ST terminator", []string{esc + "]7501;state=blocked" + st}, []State{Blocked}},
		{"all four amid output", []string{"$ ls\r\n" + esc + "]7501;state=working" + bel + "file\r\n" +
			esc + "]7501;state=blocked" + st + "Allow? " + esc + "]7501;state=done" + bel + esc + "]7501;state=idle" + st},
			[]State{Working, Blocked, Done, Idle}},
		{"split in the introducer", []string{esc, "]75", "01;state=done" + bel}, []State{Done}},
		{"split in the state", []string{esc + "]7501;state=wor", "king" + bel}, []State{Working}},
		{"split inside ST", []string{esc + "]7501;state=idle" + esc, "\\"}, []State{Idle}},
		{"one byte per read", strings.Split(esc+"]7501;state=blocked"+st, ""), []State{Blocked}},
		{"unknown state ignored", []string{esc + "]7501;state=sleeping" + bel}, nil},
		{"extra fields", []string{esc + "]7501;app=x:state=error:id=1" + bel}, []State{Error}},
		{"query ignored", []string{esc + "]7501;?" + bel}, nil},
		{"no state field", []string{esc + "]7501;app=claude-code" + bel}, nil},
		{"other OSC ignored", []string{esc + "]0;title" + bel + esc + "]7501;state=done" + bel}, []State{Done}},
		{"CSI ignored", []string{esc + "[31mred" + esc + "[0m" + esc + "]7501;state=idle" + bel}, []State{Idle}},
		{"broken ST restarts the escape", []string{esc + "]7501;state=done" + esc + "]7501;state=idle" + bel}, []State{Idle}},
		{"oversized payload dropped", []string{esc + "]7501;" + strings.Repeat("x", 8192) + bel + esc + "]7501;state=done" + bel}, []State{Done}},
		{"unterminated waits", []string{esc + "]7501;state=done"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var p oscParser
			var got []State
			for _, ch := range c.chunks {
				got = append(got, stateOf(p.Feed([]byte(ch)))...)
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("states = %v, want %v", got, c.want)
			}
		})
	}
}

// TestOSCParserReadsRealClaudeCodeCapture feeds the OSC 7501 reports captured
// from Claude Code 2.1.337 in a PTY (testdata/claude-code-2.1.337.osc7501,
// user content replaced): key=value fields joined by ":", ended by BEL.
func TestOSCParserReadsRealClaudeCodeCapture(t *testing.T) {
	raw, err := os.ReadFile("testdata/claude-code-2.1.337.osc7501")
	if err != nil {
		t.Fatal(err)
	}
	var p oscParser
	got := stateOf(p.Feed(raw))
	want := []State{Idle, Working, Working, Blocked, Blocked, Clear, Clear}
	if !slices.Equal(got, want) {
		t.Fatalf("states = %v, want %v", got, want)
	}
}

func stateOf(rs []Report) []State {
	var out []State
	for _, r := range rs {
		out = append(out, r.State)
	}
	return out
}
