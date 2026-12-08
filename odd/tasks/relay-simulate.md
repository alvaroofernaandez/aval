# Relay simulate: replay simulator and quality pilot protocol (#74, part 1)

Status: plan. Scope is AC-1 to AC-5 of #74. The pilot RUN (about 40M tokens) and the change of #64's defaults are owner decisions and stay out.

## Goal

`aval relay simulate` replays local Claude Code transcripts against relay policies, calling the real `relay.Policy.Decide`, and reports each policy's cost with a bootstrap 95% interval. Read-only, no network, a separate command that hooks and the statusline never load.

## Design

| Piece | Decision |
| :--- | :--- |
| Package | `internal/relay/simulate`, allowed by the existing `internal/relay/*` rule (imports only `internal/relay`). No ADR change. The package does no I/O: the command opens the files and passes readers. |
| Prices | The command injects `usage.PriceFor`; the package derives read, 5 min write (table), 1 h write (2x input) and output. No second price table. |
| Streams | One stream per (transcript file, sidechain flag). Duplicate lines of one message (same message id + request id) count once. |
| TTL | Per request: the class of the latest cache write (1 h or 5 min) carried forward. No write seen: unknown, the cache is never cold (same as `Decide`). |
| Cache model | Warm: the previous context is read, the growth is written. Cold (age over TTL), first request, or a shrink: the whole context is written. |
| Replay | The virtual context follows the recorded growth. A recorded shrink (native compaction) shrinks the virtual context only when it is larger than the recorded one, so a policy that already relayed does not pay it. |
| Strategies | `recorded` (the replay with no intervention), native compaction at N tokens (summary call plus rewrite), and relay policies decided by `Decide` on a `Snapshot` (tokens of the next request, cache age, TTL, measured floor). After a relay the context is floor + capsule + tail. |
| Actual cost | Computed from the recorded usage fields and shown next to the modelled `recorded` row, so the model error is visible. |
| Interval | 1,000 paired resamples over sessions, fixed seed, percentile 2.5 and 97.5, for each total and for the difference with `recorded`. |
| Sweep | One-dimensional grids for `HardTokens` and `ColdMinTokens`; best = lowest total; flagged significant only when the interval of the difference with the default excludes 0. |

## Work units (chained PRs, each under 400 changed lines)

1. `feat(relay): replay engine for the simulator`: plan, deck, reader, price, cache model, strategies, import guards.
2. `feat(relay): bootstrap interval and sweep for the simulator`: stats, sweep, table and JSON renderers.
3. `feat(relay): aval relay simulate command`: flags, roots, dispatch, generated docs lines.
4. `docs(relay): quality pilot protocol`: tasks, checks, arms, scores. Versioned, never run here.

## Tests (RED first, each on an assertion)

| AC | Test |
| :--- | :--- |
| AC-1 | fixtures tree hash unchanged after a run; only `relay_simulate.go` imports the package; the package imports no `os`/`net`; a policy flips the outcome through `Decide` |
| AC-2 | golden table and JSON on a synthetic fixture set; interval brackets the point estimate |
| AC-3 | synthetic set with a known optimal `HardTokens` and `ColdMinTokens` |
| AC-4 | same fixture with 5 min and 1 h writes gives a different cold trigger |
| AC-5 | stylised cold case: 150k context on an 85k floor saves 130k input-equivalent tokens; local aggregate run compared with the published table |

## Out of scope (owner decisions)

- Running the quality pilot (AC-6).
- Changing #64's defaults or the cost-model doc numbers (AC-7). The report suggests; nothing is applied.
- The calibration writer left by #71: not needed by AC-1 to AC-5, so not done.
- Other runtimes: only Claude Code transcripts exist.
- Privacy: fixtures are synthetic and carry no text; the local comparison reports aggregates only.
