package pty

import (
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
		{"BEL terminator", []string{esc + "]7501;working" + bel}, []State{Working}},
		{"ST terminator", []string{esc + "]7501;blocked" + st}, []State{Blocked}},
		{"all four amid output", []string{"$ ls\r\n" + esc + "]7501;working" + bel + "file\r\n" +
			esc + "]7501;blocked" + st + "Allow? " + esc + "]7501;done" + bel + esc + "]7501;idle" + st},
			[]State{Working, Blocked, Done, Idle}},
		{"split in the introducer", []string{esc, "]75", "01;done" + bel}, []State{Done}},
		{"split in the state", []string{esc + "]7501;wor", "king" + bel}, []State{Working}},
		{"split inside ST", []string{esc + "]7501;idle" + esc, "\\"}, []State{Idle}},
		{"one byte per read", strings.Split(esc+"]7501;blocked"+st, ""), []State{Blocked}},
		{"unknown state ignored", []string{esc + "]7501;sleeping" + bel}, nil},
		{"other OSC ignored", []string{esc + "]0;title" + bel + esc + "]7501;done" + bel}, []State{Done}},
		{"CSI ignored", []string{esc + "[31mred" + esc + "[0m" + esc + "]7501;idle" + bel}, []State{Idle}},
		{"broken ST restarts the escape", []string{esc + "]7501;done" + esc + "]7501;idle" + bel}, []State{Idle}},
		{"oversized payload dropped", []string{esc + "]7501;" + strings.Repeat("x", 4096) + bel + esc + "]7501;done" + bel}, []State{Done}},
		{"unterminated waits", []string{esc + "]7501;done"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var p oscParser
			var got []State
			for _, ch := range c.chunks {
				got = append(got, p.Feed([]byte(ch))...)
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("states = %v, want %v", got, c.want)
			}
		})
	}
}
