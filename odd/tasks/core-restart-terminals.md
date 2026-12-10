# core-restart-terminals: terminals that come back after a core restart

Issue: #411 (v0.8.0 · 10). Closes #411. Unblocks aval-desktop#4 (G3).

Why: every terminal made by `run` is `NoRestart`, so a core restart ends all of
them. The desktop must get its shells and agents back, as the same terminal id.

## Behaviour

- `run` takes `"restart": true` (default false, clients unchanged). It sets
  `model.Terminal.NoRestart = false`.
- Clean `Close`: a restartable terminal that core itself stops is recorded
  `alive` with its tail (Alive to Alive refreshes the tail), not `exited`, so
  the snapshot holds `alive` and `Restore` turns it into `restoring`. A crash
  already leaves `alive` in the journal.
- `Listen`, after `Restore`: each `restoring` terminal runs its command in its
  `cwd` through `Options.Spawn`, same id, pane and `parent_id`, in terminal
  number order (a parent before its children). `restoring` until Spawn returns,
  then `alive`; a failed spawn is `exited` with code 127 and core keeps serving.
- The new process has an empty stream: `seq` restarts at 0. The saved tail is
  replayed only to a client that attaches while the state is `restoring`.
  `restoring` to `alive` is a new stream (documented in `docs/core-protocol.md`).
- `kill` stays final: recorded `exited`, never restarted.
- `aval ctl run --restart` sets the flag (wiring, no new test beyond the parse).

## Plan (TDD, one test first each, in `internal/core/api/restart_test.go`)

1. restart run, Close, Listen: same id, `alive`, Spawn twice (RED: `exited`).
2. no restart: still `exited` with its tail after reopen (guard).
3. kill then reopen: `exited`, Spawn once.
4. crash (no Close, journal replay) restarts it.
5. spawn failure on restore: `exited` 127, core serves.
6. parent starts before child; a stream after restore starts at seq 0.
7. docs, `ctl run --restart`.

## Out of scope

Resuming an agent conversation; restoring the PTY process; `tab.new` and
`pane.split` (`restart` param waits for the layout methods).
