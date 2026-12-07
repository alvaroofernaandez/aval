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
  (`TestSQLiteDriverHasFTS5`). The pinned version is v1.64.0 with
  `modernc.org/libc` v1.80.1, which need Go 1.26; the repo moved to 1.26 for
  this reason (see Measured).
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
state dir (`BenchmarkMemoryProcess10k`, release flags, Apple M4). The machine
was shared with other builds, so the load average is given:

| Case | p50 | p95 | Load average |
| --- | --- | --- | --- |
| `aval memory search` (2 x 200 runs) | 9.6 and 10.8 ms | 14.3 and 15.9 ms | about 7 to 8 |
| `aval memory context` (2 x 200 runs) | 12.0 and 12.8 ms | 16.9 and 23.8 ms | about 7 to 8 |

Both meet the 20 ms budget at the median and search meets it at p95; one
context run crossed it at p95 (23.8 ms) while the machine was loaded.

**Start-up cost of the driver, found and fixed.** With `modernc.org/libc`
v1.67.6 to v1.76.0 (the releases that build on Go 1.25), the darwin build
parsed `/etc/services` and `/etc/protocols` in an `init()` of
`honnef.co/go/netdb`: 2.9 to 3.1 ms, 3.6 MB and 44,055 allocations in every
`aval` process, hooks included (`GODEBUG=inittrace=1`; 110M instructions
retired for `aval version`, against 53M without the driver). `aval version`
took 4.6 ms on `main` and 8.3 ms with the driver, and `TestGuardHookLatency`
and `TestLessonsHookLatency` (limit 10 ms) failed. libc v1.80.1 loads the
files lazily on first use (`sync.Once`) and needs Go 1.26, so the repo
moved to Go 1.26 (Go 1.25 is out of support as well). Measured on 2026-12-07
with that version (300 runs, load average 8.6 to 9.3):

| Command | `main` | With the driver, libc v1.80.1 |
| --- | --- | --- |
| `aval version` | 7.0 ms | 6.9 ms |
| `aval hook guard` | 5.4 ms | 5.8 ms |

The `netdb` init is gone from the `inittrace` and the instructions retired
are 53.9M. The hook latency tests pass with their limits unchanged (guard
hook: min 5.4 ms, median 6.2 ms).

Cost: the binary grows by about 3.8 MB (15.4 MB to 19.4 MB, stripped,
darwin arm64); `go.mod` gains the driver and eight indirect modules. No
test in `tests/` budgets the binary size.

## Rejected alternatives

- **Keeping Engram as the only store.** 231 ms a call cannot meet the 20 ms
  budget, and no flag on the CLI skips its startup cost.
- **A cgo SQLite driver.** Breaks `CGO_ENABLED=0` cross compilation.
- **Staying on Go 1.25 with an older driver.** The libc releases that build
  on Go 1.25 run the `/etc/services` parsing in every process; a separate
  helper binary or a forked libc would have cost more than the toolchain move.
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
- `go.mod` declares `go 1.26.0` because the driver requires it; the pin test compares the minor version.
