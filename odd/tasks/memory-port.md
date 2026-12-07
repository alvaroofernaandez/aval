# memory-port: `aval memory`, a port with Engram as its first adapter

Issue: #7 (v0.6.0). Blocked by #3, closed: `aval deps` lists Engram as an
agent-layer tool with `native_substitute = #7`.

## Decisions

- **Package**: `internal/agent/memory`, a leaf under the `agent/*` rule (ADR 0002
  needs no amendment). The issue names `internal/memory`; a new top-level family
  would need an ADR amendment and buys nothing, since the port imports nothing.
- **Port** `Store`: `Save`, `Search`, `Context`, `SessionSummary`, `Export`,
  `Import`; typed errors `ErrEmpty`, `ErrNotFound`, `ErrUnsupported`,
  `ErrUnavailable`, `ErrSchema`.
- **Adapters**: `Memory` (in-memory, the reference and the contract's first
  subject) and `Engram` (drives the `engram` CLI through an injected `Runner`).
- **No SQLite adapter in this issue.** It would add a CGO or pure-Go SQLite
  dependency before any measurement says it is needed. The ADR records the
  measured latency of the Engram path and defers the embed; the port keeps the
  door open.
- **JSONL v1**: first line `{"aval_memory":1}`, then one observation per line.
  Import is idempotent by (project, topic key) when set, else by content hash.
- **Safety**: the Engram adapter always sets `ENGRAM_DATA_DIR` when a data dir
  is given. Every test passes a `t.TempDir()`; none touches `~/.engram`.

## Slices (each at most 400 changed lines)

1. Port, in-memory adapter, `TestStoreContract`, JSONL, round-trip test.
2. Engram adapter against the same contract (fake runner, plus a live run
   against a temporary store when `engram` is on PATH), `aval memory` command,
   i18n, docs, benchmark and ADR.

## Budget

`search` and `context` under 1 s with 10,000 observations (benchmark). A hook
on the hot path never calls the CLI: nothing here is wired into a hook.
