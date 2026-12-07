# The aval core model

The domain model of `aval core` (issue #12, plan `odd/tasks/core-model.md`),
in `internal/core/model`. It is pure data and pure functions plus one store on
disk; it starts no process and opens no socket.

## Entities

- **Model**: the list of workspaces.
- **Workspace**: an id, a name and its tabs.
- **Tab**: an id, a name, a layout tree and `Panes`, which maps each pane id
  to the terminal that pane shows.
- **Terminal**: an id, cwd, command, size, state, `NoRestart`, exit code and
  the last `TailMax` (16 KiB) of its output.

Ids are chosen by whoever creates the event and never change.

## Layout

A tab's layout is an immutable binary tree. A leaf is a pane id; a split has a
direction (`row` divides the width, `column` the height), a ratio out of 1000
for its first child, and two children. `Split`, `Close`, `Move` and `Resize`
return a new tree and never change their input. `Check` holds the invariants:
two children per split, a ratio from 50 to 950, each pane once. `Rects` places
the panes in a window, and the rects tile it exactly. Closing the last pane of a
tab closes the tab.

## Events

Every change is an `Event`: `workspace`, `tab`, `split`, `close`, `move`,
`resize`, `state`. `Model.Apply` checks it and returns a new model. A terminal
moves `created` to `alive` or `exited`, `alive` to `exited`, and `restoring` to
`alive` or `exited`; only `Restore` sets `restoring`.

## On disk

Under `$XDG_STATE_HOME/aval/core/`, or `~/.local/state/aval/core/` when that
variable is unset or relative:

| File | Holds | Written |
| --- | --- | --- |
| `snapshot.json` | `{"version":1,"seq":N,"model":{...}}`: the model after event N | temp file, sync, rename, then the journal is emptied |
| `journal.jsonl` | one event per line, with its `seq` | appended and synced per event |

`Load` reads the snapshot, replays journal events past its `seq`, and drops a
last line cut short. A snapshot with another `version` fails with a
`VersionError` (`errors.Is(err, ErrUnknownVersion)`); a bad line, a gap in
`seq` or an event that does not apply fails with `ErrCorruptJournal`. In both
cases nothing on disk is changed.

`Restore` gives the model after a restart: terminals that had not exited come
back `restoring` for the daemon to relaunch, and those marked `NoRestart` come
back `exited`, keeping their last output.

## Budgets

Restoring 50 terminals under 500 ms and one layout operation under 1 ms,
measured by the benchmarks in `internal/core/model/bench_test.go` and gated by
`tests/core_budget_test.go`.
