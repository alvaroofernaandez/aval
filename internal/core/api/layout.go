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

// SplitParams split Pane along Dir ("row" or "column"): the new pane goes
// second at ratio 500. Cwd defaults to the target terminal's, Command to
// [$SHELL], else ["/bin/sh"]. Restart, Cols and Rows are those of RunParams.
type SplitParams struct {
	Pane    string   `json:"pane"`
	Dir     string   `json:"dir"`
	Cwd     string   `json:"cwd,omitempty"`
	Command []string `json:"command,omitempty"`
	Restart bool     `json:"restart,omitempty"`
	Cols    int      `json:"cols,omitempty"`
	Rows    int      `json:"rows,omitempty"`
}

// SplitResult names the new pane and its terminal.
type SplitResult struct {
	Pane     string `json:"pane"`
	Terminal string `json:"terminal"`
}

// PaneCloseParams close Pane. A running terminal is killed first, with the
// rules of KillParams: ErrHasChildren unless Children is set. Closing the last
// pane of a tab closes the tab.
type PaneCloseParams struct {
	Pane     string `json:"pane"`
	Children bool   `json:"children,omitempty"`
}

// PaneMoveParams move Pane next to Target, in the same tab, along Dir.
type PaneMoveParams struct {
	Pane   string `json:"pane"`
	Target string `json:"target"`
	Dir    string `json:"dir"`
}

// PaneResizeParams grow Pane by Delta thousandths along Dir; a negative Delta
// shrinks it. Each side of a split keeps at least model.RatioMin.
type PaneResizeParams struct {
	Pane  string `json:"pane"`
	Dir   string `json:"dir"`
	Delta int    `json:"delta"`
}

// WorkspaceNewParams make workspace ID called Name; an empty ID is w<N>, N the
// first free number. An id used by any workspace, tab, pane or terminal is
// ErrBadRequest, and so is a blank Name.
type WorkspaceNewParams struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

// WorkspaceNewResult names the new workspace.
type WorkspaceNewResult struct {
	ID string `json:"id"`
}

// RenameParams set the name of the workspace or tab ID: ErrNotFound for an
// unknown id, ErrBadRequest for a blank Name.
type RenameParams struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TabNewParams make a tab in Workspace with one pane running Command in Cwd.
// Name defaults to the command, Command to [$SHELL], else ["/bin/sh"].
// Restart, Cols and Rows are those of RunParams.
type TabNewParams struct {
	Workspace string   `json:"workspace"`
	Name      string   `json:"name,omitempty"`
	Cwd       string   `json:"cwd"`
	Command   []string `json:"command,omitempty"`
	Restart   bool     `json:"restart,omitempty"`
	Cols      int      `json:"cols,omitempty"`
	Rows      int      `json:"rows,omitempty"`
}

// TabNewResult names the new tab, its pane and its terminal.
type TabNewResult struct {
	Tab      string `json:"tab"`
	Pane     string `json:"pane"`
	Terminal string `json:"terminal"`
}
