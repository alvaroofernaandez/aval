# Generative UI MCP server (#220)

Goal: any agent shows a review, checklist, kanban, form or table in aval desktop through one MCP tool served by aval core, and gets the person's answer back.

## Design

- Core protocol (still version 1, additive): `ui.show`, `ui.answer`, `ui.wait`, event `ui.shown`, error `stale`.
  - `ui.show {id?, kind, payload}` stores a panel in core memory; a new id starts at revision 1, an existing id bumps the revision. Result `{id, rev}`.
  - `ui.answer {id, rev, answer}` (desktop): `stale` when `rev` is not the current one, `not_found` for an unknown id.
  - `ui.wait {id, rev, timeout_ms}` (the MCP server): blocks for the answer to that revision; `stale` when the panel was shown again meanwhile.
- `internal/core/genui`: the five kinds with JSON schemas, payload validation, and a stdio MCP server (`aval core ui-mcp`) that dials the core socket. Tool `aval_ui`: `{kind, payload, id?}`; one tool, kind is an enum, an unknown kind names the five.
- Registration: the generated config carries the `aval-ui` server in `MCP.Servers`; Pi renders it into `mcp.json`. Claude Code reads servers from `~/.claude.json`, which `claude mcp` owns: `aval sync` runs `claude mcp get` then `claude mcp add-json aval-ui ... --scope user` (dry run prints the plan only; a same-named server aval did not create is left alone). OpenCode and Codex adapters come with #10.

## Chain (each PR at most 400 lines)

1. `feat(core)`: protocol methods, event, error, docs/core-protocol.md.
2. `feat(core)`: genui package (kinds, schemas, MCP server) and the `aval core ui-mcp` command.
3. `feat(agentcfg)`: register the server in the generated configuration.

## Tests (RED first)

- api: show/answer/wait round trip, stale answer, stale wait, unknown id.
- genui: tools/list lists five kinds with schemas, unknown kind error, form answer reaches the caller, stale answer through a simulated desktop client.
- agentcfg: Pi mcp.json holds `aval-ui`.

## Open

- Secret fields in forms (out of scope per the issue).
- Overlap: #67 `aval relay mcp` needs a stdio MCP server loop too; no shared helper is merged, so genui carries a small one.
