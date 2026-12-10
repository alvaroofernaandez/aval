# core-layout-methods: model snapshot and pane, tab and workspace methods

Issue: #409 (v0.8.0 · 08). Also finishes #411 (`restart` and `cols`/`rows` on
`tab.new` and `pane.split`). Unblocks aval-desktop#3 and #4.

Why: the desktop draws spaces, tabs and split panes, but over the protocol it can
only `run` (a one-pane tab). The model already has split, close, move and resize;
no method calls them and no method returns the layout. The desktop must not
duplicate layout logic.

## Behaviour (all additive in protocol version 1)

- `model` returns `{seq, workspaces[{id, name, tabs[{id, name, layout, panes}]}]}`;
  `panes` maps pane id to `{id, cwd, command, size, state, no_restart, parent_id,
  exit_code}`, never `tail`. `seq` is the seq of the last journaled event.
- `model.changed` carries `change.seq` (the store seq of the event). A client
  subscribes, calls `model`, and drops events with `change.seq <= seq`.
- `model.OpRename` (fields `workspace` or `tab`, `name`): unknown id not found,
  blank name `ErrBadName`.
- `workspace.new {id?, name}` -> `{id}`; empty id is `w<N>`, the first free N.
  `workspace.rename`, `tab.rename {id, name}` -> `{}`.
- `tab.new {workspace, name?, cwd, command?, restart?, cols?, rows?}` ->
  `{tab, pane, terminal}`; `pane.split {pane, dir, cwd?, command?, restart?,
  cols?, rows?}` -> `{pane, terminal}` (new pane second, ratio 500).
  `command` defaults to `[$SHELL]`, else `["/bin/sh"]`.
- `pane.close {pane, children?}` kills a running terminal (same `has_children`
  rule as `kill`), waits for its exit record, then closes the pane; the last pane
  closes the tab. `pane.move {pane, target, dir}`; `pane.resize {pane, dir, delta}`.
- Errors: `ErrNoPane`, `ErrNoWorkspace`, `ErrNoTab` -> `not_found`; `ErrBadID`,
  `ErrNoSplit`, `ErrBadLayout`, `ErrBadName`, bad `dir` -> `bad_request`; spawn
  failure -> `spawn`; core closing -> `internal`.

## Three chained PRs (each under ~400 changed lines)

1. `feat/core-model-panes`: `OpRename`, `Store.Seq`, seq on published events,
   `model` method, conformance case, docs of `model` and `change.seq`.
2. `feat/core-pane-methods`: shared spawn path, `pane.split`, `pane.close`,
   `pane.move`, `pane.resize`, error mapping, docs.
3. `feat/core-tab-workspace-methods`: `workspace.new`, `workspace.rename`,
   `tab.new`, `tab.rename`, docs. Closes #409 and #411.

## TDD (RED = an assertion, never a compile error)

PR 1: rename op (unknown id, blank name, replay) in `model_test.go`; `Store.Seq`
after appends; `model` result after run (no `tail`, `seq`), 100 terminals under
`MaxLine`; `change.seq` equals `model.seq + 1`. PR 2 and 3: one test per method
and per error code in `layout_test.go`, reopen keeps the layout, race run for
`pane.close` against the exit record.

## Out of scope

PTY resize, workspace/tab close, active tab and focus, the TUI.
