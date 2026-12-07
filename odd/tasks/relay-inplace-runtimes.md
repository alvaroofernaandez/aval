# In-place relay for Pi, OpenCode, Kilo Code, Hermes and OpenClaw (#68)

Goal: the Go side of the in-place relay for five runtimes, gated by spikes.
Spec: issue #68. Builds on #67 (`mcpserver.Options.Identify`, `relay.Generic`,
`rulesgen.Runtimes`) and the adapter protocol v1 (`relay.Handle`).

## Spikes (recorded before any shim, AC-1)

None can run here: pi, opencode, kilo, hermes and openclaw are not installed,
and the rules forbid system installs, logins and API keys.

| Spike | Runtime | Result |
|-------|---------|--------|
| P1 | Pi | not run: `pi` not installed |
| P2 | Pi | not run: `pi` not installed |
| O1 | OpenCode, Kilo | not run: `opencode` and `kilo` not installed |
| H1 | Hermes, OpenClaw | not run: `hermes` and `openclaw` not installed |

Issue rule: a runtime whose spike did not pass is never T0 and its shim is not
written. So no shim ships in this slice; the owner runs the spikes (runbook in
the PR), then each shim follows with its vector.

## Decisions

- D1. One package `internal/relay/runtime` (not five): a table of profiles,
  each with its documented vector, spike status, and whether a shim ships.
- D2. Effective vector = the floor (MCP/Rules only) while no shim ships;
  with a shim, the documented vector if the spike passed, else
  `relay.Degrade(ProbeReplace)`. Never T0 on an unrun spike.
- D3. A12 slot conflicts are a pure decision (`Conflict`), wired to the
  runtime's config reader when its format is verified by H1.
- D4. `rulesgen.Runtimes` is untouched: OpenCode stays T3 (floor) until its
  shim ships; OpenCode output is unchanged.

## Tasks

- [x] RED TestProfile_NoShimIsFloor, TestProfile_UnrunSpikeNeverT0,
      TestProfile_PassedSpikeIsT0, TestProfile_OpenCodeV1_FallsToT1,
      TestLookup_Aliases, TestConflict_*
- [x] GREEN `internal/relay/runtime`, wired as `Identify` in `aval relay mcp`
- [x] architecture model regenerated, plan deck, PR "Part of #68"

## Owner runbook (what unblocks each shim)

Tracked in follow-up issue #322 (milestone v0.7.1). #68 closes with the
profile table of PR #300; the spikes, shims, install plans and doctor
reporting continue there.

Install the runtime yourself, then record the result in #68:

- P1, P2: install `pi` (earendil-works). Does `session_before_compact` returning
  `compaction:{summary, firstKeptEntryId}` install with no model call for
  `threshold` and `overflow`? Does `ctx.compact()` hit our hook? Do background
  shells or subagents survive compaction and `newSession`?
- O1: install `opencode` and `kilo`. Does the v2 `compaction` hook with
  `event.result` install with no model call? What is the
  `session.usage.updated` payload? Which plugin generation does each run (sets
  the minimum version)?
- H1: install `hermes` and `openclaw`. Does the plugin load, is `compress()` or
  the summary provider output installed verbatim, and what happens with an
  existing context engine or provider (A12)?

Each pass flips `Spike` to `SpikePassed` and sets `Shim` in
`internal/relay/runtime`, together with the shim and its install plan.

## Left for those follow-ups (issue #322)

Shims (TS and Python), `aval sync` install plans, `aval relay doctor` reading
the plugin generation and the Hermes or OpenClaw occupant, and per-version
probes: each needs a spike result to be written against the real API.
