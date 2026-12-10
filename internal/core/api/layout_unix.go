//go:build unix

package api

import (
	"encoding/json"

	"github.com/alvaroofernaandez/aval/internal/core/model"
)

// modelSnapshot answers model with the whole model and the seq of its last
// journaled event.
func (s *Server) modelSnapshot(*conn, json.RawMessage) (any, *Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := ModelResult{Seq: s.store.Seq(), Workspaces: []WorkspaceInfo{}}
	for _, w := range s.model.Workspaces {
		wi := WorkspaceInfo{ID: string(w.ID), Name: w.Name, Tabs: []TabInfo{}}
		for _, t := range w.Tabs {
			ti := TabInfo{ID: string(t.ID), Name: t.Name, Layout: t.Layout, Panes: map[string]PaneInfo{}}
			for p, x := range t.Panes {
				ti.Panes[string(p)] = paneInfo(x)
			}
			wi.Tabs = append(wi.Tabs, ti)
		}
		out.Workspaces = append(out.Workspaces, wi)
	}
	return out, nil
}

func paneInfo(x model.Terminal) PaneInfo {
	return PaneInfo{ID: string(x.ID), Cwd: x.Cwd, Command: x.Command, Size: x.Size, State: string(x.State),
		NoRestart: x.NoRestart, ParentID: string(x.ParentID), ExitCode: x.ExitCode}
}
