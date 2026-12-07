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
- **No SQLite adapter in this issue.** It would add a CGO or pure-Go SQLite
  dependency before any measurement says it is needed. The ADR records the
  measured latency of the Engram path and defers the embed; the port keeps the
  door open.
- **JSONL v1**: first line `{"aval_memory":1}`, then one observation per line.
  Import is idempotent: it skips an observation whose content hash is held.
- **Safety**: the Engram adapter always sets `ENGRAM_DATA_DIR` when a data dir
  is given. Every test passes a `t.TempDir()`; none touches `~/.engram`.

## Slices (at most 400 lines each, chained PRs)

1. Port, in-memory adapter, contract suite. 2. JSONL and idempotent import.
3. Engram adapter. 4. `aval memory`. 5. ADR 0015, guide and the benchmark.

Budget: search and context under 1 s with 10,000 observations; no hook calls
the memory CLI.
