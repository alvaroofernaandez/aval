# 0015. The memory port ships with an own SQLite store and keeps Engram as an adapter

Status: accepted (2026-12-07)

## Context

Issue #7 asks for `aval memory`, a port over the agent's persistent memory,
with a hot-path budget of 20 ms per call. The port is `internal/agent/memory`:
`Store` (Save, Search, Context, SessionSummary, Export), a versioned JSONL
format and an idempotent `Import`. Three adapters implement it: `Memory` (in
memory, the reference), `Engram`, which drives the `engram` CLI (v3.7.2), and
`SQLite`, an own store. All pass `RunStoreContract`
(`internal/agent/memory/contract_test.go`).

The first delivery measured the Engram path and deferred the own store.
Measured on 2026-12-07 (Apple M4, Engram 3.7.2, a throwaway store through
`ENGRAM_DATA_DIR`, 10,000 observations, `go test -bench 'Search10k|Context10k'
./internal/agent/memory/`):

| Operation | Per call |
| --- | --- |
| `Memory.Search` | 0.23 ms |
| `Engram.Search` (one CLI process) | 243 ms |
| `Engram.Context` (one CLI process) | 231 ms |
| `engram search` on an empty store | 233 ms; `engram version`: 17 ms |

The empty-store figure shows the cost is not the search: each CLI call spends
about 0.2 s before answering, and it prints "Could not check for updates:
GitHub API returned 403" while offline, so it tries the network first (a
reading of that message, not verified in Engram's source). 231 ms cannot meet
a 20 ms budget, so the owner decided to build the own store.

## Decision

- **Add the `SQLite` adapter and make it the default of `aval memory`.** One
  file, `$XDG_STATE_HOME/aval/memory/memory.db` (`~/.local/state/aval/memory/`
  without the variable), mode 0600: SQLite with an FTS5 index over title and
  content, kept in step by triggers. Search matches every word of the query
  as a word or the start of one; the query is quoted word by word, so no text
  is read as FTS5 syntax.
- **Pure Go driver, `modernc.org/sqlite`.** GoReleaser builds darwin, linux
  and windows with `CGO_ENABLED=0`, which rules out cgo drivers. FTS5 is
  compiled into the driver (`SQLITE_ENABLE_FTS5`) and a test proves it
  (`TestSQLiteDriverHasFTS5`). The pinned version is v1.46.0, the newest that
  needs only Go 1.24; later ones need Go 1.26 and would raise the toolchain
  pin of the whole repo for no feature this store uses.
- **Engram stays selectable**: `--store engram` or `AVAL_MEMORY_STORE=engram`
  (the flag wins). Nothing else changes for a caller; `aval memory` has one
  syntax for both stores.
- **The port keeps the move lossless in both directions.**
  `TestMigrationWithSQLiteIsLosslessBothWays` exports through JSONL from the
  simulated and the real Engram into SQLite and back: same count and hash, and
  a second import adds nothing.
- **Moving the owner's real Engram data is an owner action, not run by any
  test or by this change:**
  `aval memory export engram.jsonl --store engram && aval memory import engram.jsonl`
  (the export refuses to overwrite a file; compare with `aval memory export
  --store engram` and `aval memory export` afterwards).

## Measured

Whole process, from exec to exit, over 10,000 observations in a throwaway
state dir (`BenchmarkMemoryProcess10k`, 100 and 200 runs per case, Apple M4).
The machine was shared with other builds, so two conditions are reported:

| Case | p50 | p95 |
| --- | --- | --- |
| `aval memory search`, quiet (100 runs) | 14.4 ms | 16.9 ms |
| `aval memory context`, quiet (100 runs) | 11.1 ms | 15.0 ms |
| `aval memory search`, load average about 16 (2 x 200 runs) | 17.9 and 18.7 ms | 34.7 and 29.4 ms |
| `aval memory context`, load average about 16 (2 x 200 runs) | 14.5 and 14.7 ms | 21.4 and 19.7 ms |

Breakdown, `hyperfine` with the load at about 16: a no-op process
(`/usr/bin/true`) takes 1.2 ms and `aval version` takes 7.1 ms on `main`
without the SQLite driver but 9.6 ms with it (300 runs each, same
conditions): linking the driver adds about 2.5 ms to every `aval` process,
hooks included, although the package inits themselves measure under 0.1 ms
(`GODEBUG=inittrace=1`); the cost is in loading the larger binary, a reading
not profiled. So the floor of a call is aval's own process start, 7 to 10 ms,
and the open, query and print add 5 to 8 ms on a store of 10,000
observations. The budget holds at the median in every run and at the 95th
percentile on a quiet machine; under load the process start, not the query,
is what crosses 20 ms. Nothing was tuned.

The extra start-up has a consequence: `TestGuardHookLatency` and
`TestLessonsHookLatency` (limit 10 ms) fail with the driver
linked in on a loaded machine and pass on `main` under the same load. That
trade-off is open for the owner: relax those limits, or keep the driver out
of the hook path (a separate helper binary for `aval memory`).

Cost: the binary grows by 3.8 MB (15.3 MB to 19.1 MB, stripped, darwin
arm64); `go.mod` gains the driver and eight indirect modules. No test in
`tests/` budgets the binary size.

## Rejected alternatives

- **Keeping Engram as the only store.** 231 ms a call cannot meet the 20 ms
  budget, and no flag on the CLI skips its startup cost.
- **A cgo SQLite driver.** Breaks `CGO_ENABLED=0` cross compilation.
- **The latest `modernc.org/sqlite`.** Needs Go 1.26 and `golang.org/x/sys`
  v0.49; the repo pins Go 1.25.
- **Speaking Engram's MCP or HTTP API instead of the CLI.** More surface to
  fake in CI, and it does not make the own store unnecessary.
- **A new top level `internal/memory` package.** It would need an ADR 0002
  amendment; the port imports nothing internal, so it sits in the `agent/*`
  leaves.

## Consequences

- `Engram.Search` returns the previews the CLI prints (content cut at about
  300 characters); only `Export` returns full records. The `SQLite` adapter
  returns full text.
- The own store and Engram are two sources of truth until the owner migrates;
  `aval memory` reads only the one it opens.
- The Engram adapter reads one sentence of CLI output ("unknown project") to
  tell an empty project from a failure, because the CLI has no error code.
- Every test passes a temporary data or state dir; `TestEngramNeverRunsWithoutItsDataDir`
  fails when a call could reach Engram's default store, and the CLI tests set
  `XDG_STATE_HOME` so none reaches the real aval state.
- Revisit the Go pin of the driver when the repo moves to Go 1.26.
