# core-resize: resize a terminal's PTY over the protocol

Issue: #410 (v0.8.0 · 09). Closes #410. Unblocks aval-desktop#3 and #4.

Why: core never sets the PTY size (`stty size` prints `0 0`), so full-screen
programs draw wrong. A client must set the size at `run` and on every pane change.

## Behaviour

- `resize {id, cols, rows}` -> `{}`; both 1..65535. Unknown id `not_found`,
  exited `not_running`, missing or out-of-range `bad_request`.
- `run` takes optional `cols` and `rows`, both or none (else `bad_request`).
- `api.Terminal.Resize(rows, cols uint16) error`; `Spawner` gains a `Size`
  argument (zero: the PTY default). `ptyTerm` calls `Session.Resize`; start uses
  `creack/pty` `StartWithSize` through `pty.StartSize`.
- Additive within protocol version 1 (no bump), like `parent` and `workspace`.
- The size is not stored in `model.Terminal`: the desktop resends it on connect.
  Stated in `docs/core-protocol.md`.
- `tab.new` / `pane.split` (#409) are not on main: they take the same params when
  they land.

## Plan (TDD, RED first)

1. api: `resize` errors, forwarding, isolation between terminals (fake term). RED: unknown method.
2. api: `run` cols/rows pair validation and size reaching the Spawner.
3. cmd/aval: real PTY: `run` at 100x30 prints `30 100`; resize to 90x25 then `stty size`.
4. pty: `StartSize`; Windows `startPty` takes a size (not run locally).
5. Docs: `docs/core-protocol.md`, CHANGELOG line.
