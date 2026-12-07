# core-socket: the socket API, the event stream and `aval ctl`

Issue: #13 (v0.4.0 · 03). Closes #13. Milestone v0.4.0 · aval core.
Builds on #12 (`internal/core/model`, PRs #228 to #232).

Why: Herdr's value for delegating work is `hc`: run a command in the
background, send it text, wait for its result. `aval core` needs one stable
API that every client uses (`aval ctl` first, the GPUI desktop of ADR 0011
next), so no client couples its logic to the daemon.

## Behaviour

- **Packages.** `internal/core/api` holds the protocol types and the server;
  `internal/core/client` dials, shakes hands and calls. Both are `core/*`, so
  the ADR 0002 allowlist stays as it is. `cmd/aval/ctl.go` is the CLI.
- **Protocol.** JSON lines over a unix socket. A request is
  `{"id":N,"method":"…","params":{…}}`, a response `{"id":N,"result":…}` or
  `{"id":N,"error":{"code":"…","message":"…"}}`, an event
  `{"event":"…",…}` with no id. The first request must be `hello` with
  `{"version":1}`; a mismatch answers error code `version` and the client
  returns a `*client.VersionError` matching `client.ErrVersion`.
- **Methods.** `hello`, `ls`, `run`, `send`, `wait`, `kill`, `subscribe`.
- **Socket.** `$XDG_RUNTIME_DIR/aval/core.sock` when that variable is an
  absolute path, else `core.sock` in the state dir of #12. The directory is
  0700, the socket 0600. Peer credentials are checked where the standard
  library reaches them (`SO_PEERCRED` on Linux, `LOCAL_PEERCRED` on macOS); a
  connection from another uid gets error code `peer` and is closed.
- **Single instance.** The server takes an exclusive `flock` on
  `<state dir>/core.lock` before it touches the socket or the store. A second
  server fails with `*api.RunningError` matching `api.ErrRunning`; only then is
  a stale socket file removed.
- **Model wiring.** The server owns the `model.Model` and the `*model.Store`:
  every change is `Apply`, then `Append`; `Snapshot` runs at start (after
  `Load` and `Restore`) and on close, never between an `Apply` and its
  `Append`. `run --bg` terminals live in a workspace `bg`, one tab each, with
  ids `tN` chosen by the server (`tN.tab`, `tN.pane`), and are marked
  `NoRestart`.
- **Terminal seam.** `api.Spawner` starts a command and returns an
  `api.Terminal` (`Write`, `Kill`); the terminal reports output, agent state and
  exit through an `api.Sink`, one call at a time. Tests use a fake; until #11
  lands the real one runs the command on pipes (no PTY).
- **Events.** `terminal.output` (base64 bytes), `agent.state`,
  `model.changed` (the model event applied) and `terminal.gap`. A client
  subscribes to all terminals or to a list. Order per terminal is the order the
  sink saw. `worktree.changed` is reserved for #14.
- **Backpressure.** Each client has a bounded queue of 256 events. When it is
  full, the oldest `terminal.output` is dropped and counted; the next event of
  that terminal is preceded by `terminal.gap` with the count. `agent.state` and
  `model.changed` are never dropped: a full queue with nothing droppable closes
  that client. Publishing never waits on a socket.
- **`aval ctl`.** `serve`, `run --bg <cmd…>`, `send <id> <text>`,
  `wait <id> [--timeout D]`, `ls [--json]`, `kill <id>`. Exit codes: 0 done,
  1 error, 2 usage, 3 core not running, 124 `wait` timeout; `wait` otherwise
  exits with the terminal's own code. Human text in English and Spanish
  (`internal/i18n`); `--json` stays English and is pinned by a golden file.
- **Windows.** The server and the lock are `//go:build unix`; on Windows
  `api.Listen` returns `api.ErrUnsupported`. Named pipes are out of scope.
  `GOOS=windows go vet ./...` stays green.

## Tasks

- [ ] **T1 server and handshake**: protocol types, lock, socket, peer check,
  `hello`, `ls`; the client (RED: `ls` on a fresh server returns an empty list).
- [ ] **T2 terminals and model**: the seam, `run`, `send`, `wait`, `kill`,
  journal and snapshot wiring (RED: `run` then `ls` lists `t1` alive).
- [ ] **T3 event stream**: `subscribe`, per-client queue, gap marker,
  order per terminal (RED: a full queue drops the oldest output, not
  `agent.state`; a client that never reads does not stop `run`).
- [ ] **T4 `aval ctl`**: commands, exit codes, i18n, `ls --json` golden, the
  pipe spawner (RED: `wait --timeout` exits 124).
- [ ] **T5 docs**: `docs/core-protocol.md` for the Rust client, a guide section,
  a `CHANGELOG.md` Unreleased entry.

PRs, chained, each at most 400 changed lines: plan and deck · T1 · T2 · T3 ·
T4 · T5. The last one says `Closes #13`.

## Decisions taken

- JSON lines, not a length-prefixed or binary frame: any language reads it
  with a line reader, and the issue asks for it.
- A server-side `wait` with a timeout instead of a client that filters events:
  one request, one answer, nothing to subscribe to.
- `flock` on a lock file, not "is the socket answering": no race between two
  starts, and the kernel drops the lock when the process dies.
- Drop output, never state: the output is noise a client can re-read from the
  tail; a lost state change leaves a client wrong.
- Peer credentials through `syscall` only (no `x/sys`), per the dependency
  budget; other unix systems rely on the 0700 directory and the 0600 socket.

## Out of scope

- PTYs, OSC 7501 parsing and reattach: #11 plugs its terminal into
  `api.Spawner`.
- Relaunching `restoring` terminals after a restart, starting the daemon on
  demand, worktrees and `Terminal.ParentID` (#14), the TUI, TCP or remote
  access, named pipes on Windows.
