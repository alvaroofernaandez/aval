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
| `ls` | none | `[{"id", "command", "cwd", "state", "exit_code", "parent", "workspace"}]` |
| `run` | `{"command": ["sh", "-c", "..."], "cwd": "/abs/dir", "parent": "t1", "workspace": "task-a"}` | `{"id": "t1"}` |
| `send` | `{"id": "t1", "data": "<base64>"}` | `{}`, bytes typed as they are |
| `wait` | `{"id": "t1", "timeout_ms": 5000}` | the `ls` entry plus `"tail": "<base64>"` |
| `kill` | `{"id": "t1", "children": true}` | `{}`; an exited terminal is not an error |
| `task.new` | `{"cwd": "/abs/repo", "name": "login-fix", "base": "main"}` | `{"name", "path", "branch", "port", "workspace"}` |
| `task.ls` | `{"cwd": "/abs/repo"}` | `[{"name", "path", "branch", "port", "workspace"}]` |
| `task.rm` | `{"cwd": "/abs/repo", "name": "login-fix"}` | `{"branch_kept": false}` |
| `subscribe` | `{"terminals": ["t1"]}`, empty for every terminal | `{}`, then events |
| `ui.show` | `{"id": "u1", "kind": "form", "payload": {...}}`, `id` empty for a new panel | `{"id": "u1", "rev": 1}` |
| `ui.answer` | `{"id": "u1", "rev": 1, "answer": {...}}` | `{}` |
| `ui.wait` | `{"id": "u1", "rev": 1, "timeout_ms": 5000}` | `{"answer": {...}}` |

`parent` and `workspace` of `run` are optional (added in version 1, older clients
are unaffected). `parent` is a terminal that is still running; the new terminal
records it (`ls` shows it, empty for a root) and the record survives a restart.
`workspace` is where the terminal's tab goes, `bg` when empty, and it is created
when it does not exist yet. A parent that is unknown is `not_found`, one that has
exited is `not_running`, and a workspace id the model already uses is `bad_request`.

`kill` of a terminal with live sub-agents (its children, grandchildren and so on) is
refused with `has_children` and the message ends with their ids after a colon, for
example `t1 has live children: t2 t3`; send it again with `"children": true` to stop
them first, deepest first. `ls` always shows the `workspace`.

A task is a git worktree of the repo holding `cwd` (the main checkout, also when `cwd`
is inside one of its worktrees): `task.new` creates or reuses `<repo>/.worktrees/<name>`
on branch `<name>` made from `base` (HEAD when empty), copies the repo's ignored `.env*`
files except `.env.example`, and writes a `PORT=` line to its `.env.local` unless it
already has one. The port is 3100 to 3599, no two tasks of a repo share one, and it
stays the same because it is stored in `.env.local`. `workspace` is `task-<name>`: pass
it to `run` to start an agent in the task. `task.rm` refuses a worktree with
uncommitted changes (`dirty`), removes it otherwise, and deletes the branch only when
it is merged (`branch_kept` is true when it was left). An unknown task is `not_found`;
a bad name, an unknown `base` or a `cwd` that is not a repo is `bad_request`.

`state` is `created`, `alive`, `restoring` or `exited`. `wait` without `timeout_ms`
waits until the terminal exits. Byte fields (`data`, `tail`) are base64, as Go encodes
`[]byte`. A subscribed connection should make no further requests.

## Generative UI panels

An agent shows a panel (a review, checklist, kanban, form or table; core stores `kind`
and `payload` as they come and does not check them) and waits for the person's answer.
Panels live in core's memory, not in the persistent model. Showing a panel again with
its `id` replaces it and raises `rev` by one. `ui.answer` is for the desktop: it
returns `stale` when `rev` is not the current revision, `not_found` for an unknown
`id`, and `bad_request` for a second answer to the same revision. `ui.wait` returns the
answer to `rev`, at once when it already came; it returns `stale` when the panel is
shown again meanwhile (the agent should show it again), and `timeout` when
`timeout_ms` runs out. These methods were added within version 1.

Agents reach them through `aval ctl ui-mcp`, a stdio MCP server with one tool,
`aval_ui` (`kind`: `review`, `checklist`, `kanban`, `form` or `table`; `payload`; and
`id` to show a panel again). The generated configuration registers it as the MCP server
`aval-ui`: Pi gets it in `mcp.json`, and `aval sync` registers it with Claude Code at the
user scope through `claude mcp add-json` (`aval sync --dry-run` only prints the plan;
a server of that name that aval did not create is left alone). The tool
returns `{"id", "rev", "answer"}`; a `stale` failure tells the agent to show the panel again.

## Events

| Event | Fields | Meaning |
| --- | --- | --- |
| `terminal.output` | `terminal`, `data` (base64) | bytes the terminal printed |
| `agent.state` | `terminal`, `state` | the agent's state in that terminal, as the PTY layer parses it from the output (#11) |
| `terminal.gap` | `terminal`, `dropped` | that many outputs of the terminal were dropped here |
| `ui.shown` | `ui` (`id`, `kind`, `rev`, `payload`) | a panel was shown or shown again; sent to every subscriber |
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
| `not_found` | no terminal or panel with that id |
| `dirty` | `task.rm` of a worktree with uncommitted changes |
| `has_children` | `kill` of a terminal with live sub-agents and no `children` |
| `not_running` | `send` to a terminal that has exited |
| `timeout` | `wait` or `ui.wait` ran out of `timeout_ms` |
| `stale` | `ui.answer` or `ui.wait` on a revision the panel has left |
| `spawn` | the command could not start (the terminal is recorded `exited` with 127) |
| `internal` | anything else; the message says what |

## Conformance

A client in any language is correct when it passes the conformance suite of this
repository, not when it shares Go code (ADR 0008, ADR 0011). The suite plays the core:

```
aval ctl conformance --protocol 1 -- <client command and arguments>
```

`--protocol` pins the version the client targets (an `aval` without a suite for it
fails). For each case the runner listens on a temporary unix socket, starts the client
command, plays the case's script and compares what the client printed. It prints `ok`
or `FAIL <case>: <reason>` per case and exits 1 when any fails.

The cases are JSON files in `internal/core/api/conformance/v1/`: `client` (what the
client does once connected), `script` (`recv` a request the client must send, `send`
a line the core sends, `close`) and `expect` (the lines the client must print). In a
`recv`, a string `"@name"` binds the value the client sent (its request id) and a
`send` repeats it; two names must bind different values, and a request id must be a
positive integer. A `recv` lists the fields the request must have; extra fields pass.

The client under test is a small adapter around the client library, run once per case
with `AVAL_CONFORMANCE_SOCKET` (the socket), `AVAL_CONFORMANCE_CASE_FILE` (the case
file) and `AVAL_CONFORMANCE_PROTOCOL`. It connects the way the library does, with the
handshake, and prints one JSON line to stdout for each step, then exits 0:

| Step | Line |
| --- | --- |
| connect | `{"connect": "ok"}`, or `{"connect": "error", "code": "<error code>"}` (`""` when the failure is not an error response) |
| each `{"call": method, "params": ...}` of `client` | `{"result": <result>}` or `{"error": {"code", "message"}}` |
| each `{"events": n}` of `client` | `n` lines `{"event": <the event as received>}`, in arrival order |

Protocol 1 covers the handshake (hello first, a refused version, a refused peer),
request ids, error shapes and the order of events. It does not yet check the params
and results of each method beyond `hello`, `ls`, `subscribe` and the errors above;
a case for a method is added with the method.
