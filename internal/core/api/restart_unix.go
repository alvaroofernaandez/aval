//go:build unix

package api

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/core/model"
)

// paned is a terminal and the pane holding it.
type paned struct {
	pane model.ID
	t    model.Terminal
}

// restoring is the terminals the model holds as restoring, by terminal number
// so that a parent comes before its children. Hold s.mu.
func (s *Server) restoring() []paned {
	var out []paned
	for _, w := range s.model.Workspaces {
		for _, tab := range w.Tabs {
			for p, x := range tab.Panes {
				if x.State == model.Restoring {
					out = append(out, paned{p, x})
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b paned) int { return cmp.Compare(termNum(a.t.ID), termNum(b.t.ID)) })
	return out
}

// termNum is the k of terminal id tk, 0 for any other id.
func termNum(id model.ID) int {
	k, _ := strconv.Atoi(strings.TrimPrefix(string(id), "t"))
	return k
}

// restart runs the command of every restoring terminal again, with its id and
// pane. The new process has a new, empty stream, so its seq starts at 0 and
// the saved tail is no longer replayed. A command that does not start leaves
// the terminal exited with 127, as run does.
func (s *Server) restart() {
	s.mu.Lock()
	todo := s.restoring()
	s.mu.Unlock()
	for _, x := range todo {
		id := x.t.ID
		l := &live{pane: x.pane, done: make(chan struct{}), cwd: x.t.Cwd}
		s.mu.Lock()
		l.at = s.now()
		s.live[id] = l
		s.streamOf(id)
		s.mu.Unlock()
		var t Terminal
		err := fmt.Errorf("this core starts no terminals")
		if s.o.Spawn != nil {
			t, err = s.o.Spawn(x.t.Command, x.t.Cwd, Size{}, terminalEnv(id), sink{s, id}) // core keeps no size: the client sends resize
		}
		if err != nil {
			s.exited(id, 127)
			continue
		}
		s.mu.Lock()
		l.t = t
		if s.live[id] == l { // its Exit did not come first
			if err := s.apply(model.Event{Op: model.OpState, Pane: x.pane, State: model.Alive}); err != nil && s.failed == nil {
				s.failed = fmt.Errorf("api: recording the restart of %s: %w", id, err)
			}
		}
		s.mu.Unlock()
	}
}
