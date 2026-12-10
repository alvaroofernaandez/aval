package api

import "github.com/alvaroofernaandez/aval/internal/core/model"

// ModelResult is the model method's result: every workspace with its tabs,
// layout trees and panes, as of Seq, the seq of the last journaled model event.
// A client that subscribes, calls model and drops each model.changed whose
// change.seq is not above Seq has the model without a gap or a duplicate.
type ModelResult struct {
	Seq        uint64          `json:"seq"`
	Workspaces []WorkspaceInfo `json:"workspaces"`
}

// WorkspaceInfo is one workspace of the model.
type WorkspaceInfo struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Tabs []TabInfo `json:"tabs"`
}

// TabInfo is one tab: its layout tree and, by pane id, the terminal of each
// leaf of it.
type TabInfo struct {
	ID     string              `json:"id"`
	Name   string              `json:"name"`
	Layout *model.Node         `json:"layout"`
	Panes  map[string]PaneInfo `json:"panes"`
}

// PaneInfo is the terminal of a pane. It has no output tail: up to 16 KiB per
// terminal would pass MaxLine with many terminals; a client gets output from
// subscribe with replay.
type PaneInfo struct {
	ID        string     `json:"id"`
	Cwd       string     `json:"cwd"`
	Command   []string   `json:"command"`
	Size      model.Size `json:"size"`
	State     string     `json:"state"`
	NoRestart bool       `json:"no_restart"`
	ParentID  string     `json:"parent_id"`
	ExitCode  int        `json:"exit_code"`
}
