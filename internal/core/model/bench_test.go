package model

import (
	"bytes"
	"fmt"
	"testing"
)

// fifty describes 50 running terminals: five tabs of ten panes, each terminal
// with a full output tail, one in five marked NoRestart.
func fifty() []Event {
	events := []Event{{Op: OpWorkspace, Workspace: "w", Name: "bench"}}
	tail := bytes.Repeat([]byte("x"), TailMax)
	for i := range 5 {
		for j := range 10 {
			p, x := ID(fmt.Sprintf("p%d-%d", i, j)), term(ID(fmt.Sprintf("x%d-%d", i, j)))
			x.NoRestart = j%5 == 0
			switch {
			case j == 0:
				events = append(events, Event{Op: OpTab, Workspace: "w", Tab: ID(fmt.Sprint("t", i)), Pane: p, Terminal: x})
			default:
				events = append(events, Event{Op: OpSplit, Target: ID(fmt.Sprintf("p%d-%d", i, j-1)), Pane: p,
					Dir: []Dir{Column, Row}[j%2], Terminal: x})
			}
			events = append(events, Event{Op: OpState, Pane: p, State: Alive},
				Event{Op: OpState, Pane: p, State: Alive, Tail: tail})
		}
	}
	return events
}

// BenchmarkRestore50Terminals measures a daemon restart: load the snapshot,
// replay the journal (half the events) and restore every terminal.
func BenchmarkRestore50Terminals(b *testing.B) {
	dir := b.TempDir()
	s, m, err := Load(dir)
	if err != nil {
		b.Fatal(err)
	}
	events := fifty()
	for i, e := range events {
		if m, err = m.Apply(e); err != nil {
			b.Fatal(err)
		}
		if err := s.Append(e); err != nil {
			b.Fatal(err)
		}
		if i == len(events)/2 {
			if err := s.Snapshot(m); err != nil {
				b.Fatal(err)
			}
		}
	}
	for b.Loop() {
		_, m, err := Load(dir)
		if err != nil || len(Panes(m.Restore().Workspaces[0].Tabs[4].Layout)) != 10 {
			b.Fatalf("restore: %v", err)
		}
	}
}

func benchApply(b *testing.B, e Event) {
	m := replay(b, fifty())
	for b.Loop() {
		if _, err := m.Apply(e); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLayoutSplit(b *testing.B) {
	benchApply(b, Event{Op: OpSplit, Target: "p2-5", Pane: "new", Dir: Row, Terminal: term("x-new")})
}

func BenchmarkLayoutClose(b *testing.B) { benchApply(b, Event{Op: OpClose, Pane: "p2-5"}) }

func BenchmarkLayoutMove(b *testing.B) {
	benchApply(b, Event{Op: OpMove, Pane: "p2-5", Target: "p2-0", Dir: Column})
}

func BenchmarkLayoutResize(b *testing.B) {
	benchApply(b, Event{Op: OpResize, Pane: "p2-5", Dir: Row, Delta: 50})
}
