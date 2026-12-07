# core-model: workspaces, tabs, panes and terminals that survive a restart

Issue: #12 (v0.4.0 · 02). Closes #12. Milestone v0.4.0 · aval core.

Why: a daemon without a persistent model is only a set of PTYs. The socket API
(#13) and every client need one explicit, versioned, restorable model. The PTY
spike (#11) runs in parallel; this plan touches no PTY and no socket code.

## Behaviour

- **Package** `internal/core/model`: a `core/*` leaf that imports nothing
  internal, so the ADR 0002 allowlist and the generated model stay as they are.
- **Entities.** `Model` holds `Workspace`s; a `Workspace` holds `Tab`s; a `Tab`
  holds a layout tree and its `Pane`s; each `Pane` owns one `Terminal` (stable
  id, cwd, command, size, state, exit code, bounded output tail). Ids are chosen
  by the caller and carried by the events, so replay gives the same ids.
- **Layout.** An immutable binary tree: a leaf is a pane id, a split has a
  direction, a ratio out of 1000 and two children. `Split`, `Close`, `Move` and
  `Resize` return a new tree and never touch their input. Invariants: every
  split has two children and a ratio inside the bounds, each pane appears once,
  and the pane rects tile the window exactly (the sizes add up).
- **Events.** Every change is an `Event` (new workspace, new tab, split, close,
  move, resize, terminal state). `Model.Apply` is pure and checks the event.
- **Persistence** under `$XDG_STATE_HOME/aval/core/`, else
  `~/.local/state/aval/core/`: `snapshot.json` (`{"version":1,"seq":N,"model":…}`,
  written to a temp file, synced, renamed) and `journal.jsonl` (one event per
  line, synced). Load reads the snapshot, replays journal events past its seq and
  drops a torn last line (a cut). A snapshot with an unknown version fails with
  `ErrUnknownVersion` and nothing on disk is changed.
- **Restore.** `Restore` marks restartable terminals `restoring` (the daemon
  relaunches them) and the rest `exited`, keeping their last output.
- **Budgets.** Restore 50 terminals under 500 ms; a layout operation under 1 ms.
  Go benchmarks, gated by `tests/core_budget_test.go`.

## Tasks

- [x] **T1 layout**: tree, `Split`, `Close`, `Move`, `Resize`, `Rects`, `Check`; table tests and a fuzz test over random operation sequences (RED: split then close leaves an orphan pane).
- [x] **T2 model and events**: entities, `Apply`, terminal lifecycle, bounded tail.
- [x] **T3 store and restore**: `Restore`, state dir, atomic snapshot, journal append and replay, torn tail, unknown version.
- [x] **T4 budgets**: benchmarks and the budget guard in `tests/`.
- [x] **T5 docs**: `docs/architecture/core-model.md`, a `CHANGELOG.md` Unreleased entry.

PRs, chained, each at most 400 changed lines: plan and deck · T1 · T2 · T3 ·
T4+T5 (`Restore` moved from T2 to T3 to keep T2 under 400 lines).

## Decisions taken

- A binary tree with a ratio, not n-ary sizes: the sum holds by construction
  and `Rects` proves it in cells.
- Ids chosen by the caller and carried by events instead of a counter: replay
  needs no allocator. Generating them is left to #13.
- No interface: one store on the real file system, tested in `t.TempDir()`.
- The output tail is capped at 16 KiB per terminal; scrollback is out (issue
  non-goal).

## Out of scope

- PTYs, relaunching processes (#11) and the socket API or `aval ctl` (#13).
- Recomputing terminal sizes on layout changes: `Rects` gives them, the daemon
  applies them (#13).
