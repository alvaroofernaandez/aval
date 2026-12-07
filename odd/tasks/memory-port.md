# memory-port: `aval memory`, a port with Engram as its first adapter

Issue: #7 (v0.6.0). Blocked by #3, closed: `aval deps` lists Engram as an
agent-layer tool with `native_substitute = #7`.

## Decisions

- **Package**: `internal/agent/memory`, a leaf under the `agent/*` rule (ADR 0002
  needs no amendment). The issue names `internal/memory`; a new top-level family
  would need an ADR amendment and buys nothing, since the port imports nothing.
- **Port** `Store`: `Save`, `Search`, `Context`, `SessionSummary`, `Export`;
  the funcs `Import` and `Digest` serve every adapter. Errors: `ErrEmpty`,
  `ErrUnavailable`, `ErrBackend`, `ErrSchema`.
- **Adapters**: `Memory` (in-memory, the reference and the contract's first
  subject) and `Engram` (drives the `engram` CLI through an injected `Runner`).
- **Own store (owner decision 2026-12-07).** Engram's CLI costs about 231 ms a
  call, so the 20 ms hook budget needs an own store: a `sqlite` adapter
  (SQLite with FTS5, pure Go `modernc.org/sqlite`, no cgo) behind the same
  `Store`. It is the default of `aval memory`, in aval's state dir
  (`$XDG_STATE_HOME/aval/memory/memory.db`); Engram stays selectable with
  `--store engram` or `AVAL_MEMORY_STORE`. Search is by word prefix.
  Verified before building: FTS5 is compiled in (proved by a test), the binary
  grows 3.8 MB, `go.mod` gains the driver and a few indirect modules.
  Migrating the owner's real Engram data is an owner action, documented, never run.
- **JSONL v1**: first line `{"aval_memory":1}`, then one observation per line.
  Import is idempotent: it skips an observation whose content hash is held.
- **Safety**: the Engram adapter always sets `ENGRAM_DATA_DIR` when a data dir
  is given. Every test passes a `t.TempDir()`; none touches `~/.engram`.

## Slices (at most 400 lines each, chained PRs)

1. Port, in-memory adapter, contract suite. 2. JSONL and idempotent import.
3. Engram adapter. 4. `aval memory`. 5. ADR 0015, guide and the benchmark.
6. `sqlite` adapter and its contract. 7. Default store, `--store`, whole-process benchmark.

Budget: search and context under 1 s with 10,000 observations; the 20 ms budget is per
process call, measured from exec to exit (p50 and p95 over 50 runs).
