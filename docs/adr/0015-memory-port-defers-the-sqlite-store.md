# 0015. The memory port ships with Engram only; embedding SQLite waits

Status: accepted (2026-12-07)

## Context

Issue #7 asks for `aval memory`, a port over the agent's persistent memory,
and then a measured decision on embedding an own store (SQLite with FTS5).
The port is `internal/agent/memory`: `Store` (Save, Search, Context,
SessionSummary, Export), a versioned JSONL format and an idempotent `Import`.
Two adapters implement it: `Memory` (in memory, the reference) and `Engram`,
which drives the `engram` CLI (v3.7.2). Both pass `RunStoreContract`
(`internal/agent/memory/contract_test.go`).

Measured on 2026-12-07 (Apple M4, Engram 3.7.2, a throwaway store through
`ENGRAM_DATA_DIR`, 10,000 observations, `go test -bench 'Search10k|Context10k'
./internal/agent/memory/`):

| Operation | Per call |
| --- | --- |
| `Memory.Search` | 0.23 ms |
| `Engram.Search` (one CLI process) | 243 ms |
| `Engram.Context` (one CLI process) | 231 ms |
| `engram search` on an empty store | 233 ms; `engram version`: 17 ms |

The empty-store figure shows the cost is not the search: each CLI call
spends about 0.2 s before answering, and it prints "Could not check for
updates: GitHub API returned 403" while offline, so it tries the network first
(a reading of that message, not verified in Engram's source).

## Decision

- **Keep Engram as the only store behind the port for now.** Search and context
  over 10,000 observations are about 4 times under the 1 s budget of the issue.
- **Do not add the SQLite adapter in this issue.** It needs a dependency (CGO
  or a pure Go driver) and the measurement gives no reason: the slow part is
  Engram's process start, which an own store would avoid, but nothing calls
  `aval memory` on a path where 0.2 s matters.
- **No hook calls the memory CLI.** The 20 ms hot-path budget of the issue
  cannot hold for a CLI call that costs 231 ms; hooks keep reading local files
  (ADR 0007, `aval notes`).
- **The port keeps the move possible.** JSONL export and import between any two
  adapters was tested lossless (`TestMigrationBetweenAdaptersIsLossless`, on
  the simulated and on the real Engram): same count and hash.
- Revisit when a caller needs under 20 ms, or when Engram's CLI changes
  incompatibly. The new adapter must pass the same contract and the same
  migration test.

## Rejected alternatives

- **SQLite with FTS5 now.** Adds a dependency and a second source of truth
  with no measured need.
- **Speaking Engram's MCP or HTTP API instead of the CLI.** More surface to
  fake in CI; the CLI is what `engram export` and `import` already cover.
- **A new top level `internal/memory` package.** It would need an ADR 0002
  amendment; the port imports nothing, so it sits in the `agent/*` leaves.

## Consequences

- `Engram.Search` returns the previews the CLI prints (content cut at about
  300 characters); only `Export` returns full records. A caller that needs the
  full text uses Export.
- The Engram adapter reads one sentence of CLI output ("unknown project") to
  tell an empty project from a failure, because the CLI has no error code.
- Every adapter test passes a temporary data dir; `TestEngramNeverRunsWithoutItsDataDir`
  fails when a call could reach the default store.
