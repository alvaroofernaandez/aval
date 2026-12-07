# aval relay appserver: Codex app-server entry point and spike C2 (#324)

Goal: make `internal/relay/adapter/appserver` runnable from the CLI and record
what a real `codex app-server` does (spike C2).

## Decisions

- D1. `aval relay appserver [--sock <path>] [--thread <id>] [--text <t>] [--compact]`.
- D2. Transport is `codex app-server proxy [--sock p]` (stdio to the running
  control socket), started through the existing `cmdIO.agent` seam: the
  client in the package is reused unchanged.
- D3. No thread id: start one in the working directory. With an id: act on
  that thread (the one a TUI owns).
- D4. Capsule text comes from `--text` or stdin; it is injected as one user
  message item.

## Steps

1. RED: `TestAppServer_Command*` against a fake app-server through the seam.
2. GREEN: `relayAppServer` in `cmd/aval/relay_appserver.go`, wired in relay.go.
3. Spike C2 against the real codex 0.155.1; comment on #324 and #323.
4. Real run of the command; paste the output.
