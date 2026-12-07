# aval core protocol

The wire protocol of `aval core`, for clients written outside this repository (the
desktop app in Rust among them). The Go types are in `internal/core/api`; this page is
the short reference. Protocol version: **1**.

## Transport

- A unix socket, mode `0600`: `$XDG_RUNTIME_DIR/aval/core.sock` when that variable is an
  absolute path, else `core.sock` in the state dir (`$XDG_STATE_HOME/aval/core/`, by
  default `~/.local/state/aval/core/`). Windows named pipes are not built.
- Only the user who runs the core may connect: the server reads the peer's uid
  (`SO_PEERCRED` on Linux, `LOCAL_PEERCRED` on macOS) and answers anyone else with the
  `peer` error, then closes.
- One instance per state dir: the core holds an exclusive lock on `core.lock` there.
- UTF-8 JSON, one object per line, `\n` terminated, at most 1 MiB per line.

## Messages

| Kind | Shape | Notes |
| --- | --- | --- |
| request | `{"id": 1, "method": "ls", "params": {...}}` | `id` is the client's, a positive integer |
| response | `{"id": 1, "result": ...}` or `{"id": 1, "error": {"code": "...", "message": "..."}}` | same `id` as the request; `id` 0 is an error sent before any request was read |
| event | `{"event": "terminal.output", ...}` | no `id`; only after `subscribe` |

Requests on one connection are answered in order.

## Handshake

The first request must be `hello` with `{"version": 1}`; the answer repeats the server's
version. Any other first request gets `handshake`, a different version gets `version`,
and the connection closes after either.

## Methods

| Method | Params | Result |
| --- | --- | --- |
| `hello` | `{"version": 1}` | `{"version": 1}` |
| `ls` | none | `[{"id", "command", "cwd", "state", "exit_code"}]` |
| `run` | `{"command": ["sh", "-c", "..."], "cwd": "/abs/dir"}` | `{"id": "t1"}` |
| `send` | `{"id": "t1", "data": "<base64>"}` | `{}`, bytes typed as they are |
| `wait` | `{"id": "t1", "timeout_ms": 5000}` | the `ls` entry plus `"tail": "<base64>"` |
| `kill` | `{"id": "t1"}` | `{}`; an exited terminal is not an error |
| `subscribe` | `{"terminals": ["t1"]}`, empty for every terminal | `{}`, then events |

`state` is `created`, `alive`, `restoring` or `exited`. `wait` without `timeout_ms`
waits until the terminal exits. Byte fields (`data`, `tail`) are base64, as Go encodes
`[]byte`. A subscribed connection should make no further requests.

## Events

| Event | Fields | Meaning |
| --- | --- | --- |
| `terminal.output` | `terminal`, `data` (base64) | bytes the terminal printed |
| `agent.state` | `terminal`, `state` | the agent's state in that terminal, as the PTY layer parses it from the output (#11) |
| `terminal.gap` | `terminal`, `dropped` | that many outputs of the terminal were dropped here |
| `model.changed` | `change` (a model event) | the persistent model changed; sent to every subscriber |

Events of one kind and terminal arrive in the order they happened. An `agent.state`
is reported after the output that carried it was read, but it can reach a client a
little before or after that output: do not rely on their relative order.

A `wait` whose client hangs up is dropped; the terminal keeps running.

## Backpressure

Each subscriber has a queue of 256 events. When it is full, the oldest
`terminal.output` becomes a `terminal.gap` in place (or is merged into the gap just
before it), so a slow client loses output, never order. `agent.state`, `model.changed`
and gaps are never dropped: a queue holding only those closes the connection instead.
A client that never reads never slows the core or the other clients.

## Errors

| Code | When |
| --- | --- |
| `version` | `hello` with another protocol version |
| `handshake` | a first request that is not `hello` |
| `peer` | a connection from another user |
| `bad_request` | malformed JSON, missing params or an unknown method |
| `not_found` | no terminal with that id |
| `not_running` | `send` to a terminal that has exited |
| `timeout` | `wait` ran out of `timeout_ms` |
| `spawn` | the command could not start (the terminal is recorded `exited` with 127) |
| `internal` | anything else; the message says what |
