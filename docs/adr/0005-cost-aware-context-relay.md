# 0005. The context relay is cost-aware

Status: accepted with amendment (proposed 2026-11-23, amended 2026-11-26)

## Context

The context relay (issues #63 to #71, and #74) was specified with thresholds
as a percentage of the context window. `odd/tasks/relay-cost-model.md`,
approved by the owner on 2026-11-23, amends those specs with data from one
real week of transcripts (273 worker sessions, about $1,843 API-equivalent).
It measured, among other things: a cold prompt cache makes clearing always
win; with a warm cache clearing pays only past a request-count break-even;
the best compaction point is about 200 to 230k tokens; and the session
floor is about 58k tokens. The data covers one person and Claude Code only;
quality versus context length is unmeasured.

None of this is implemented: there is no `internal/relay` package yet.

## Decision

When built, the relay will:

- trigger on absolute tokens (`SoftTokens`, `HardTokens`, starting at 160k and
  200k, to be calibrated), with the percentage kept only as a cap for small
  windows;
- read cache age and TTL from the runtime and relay at the next turn boundary
  when the cache is cold and the context is at least 100k tokens;
- relay at the hard threshold only when the cache is warm;
- count benefit net of the startup floor, and show tokens before and after
  rather than a percentage;
- claim cost savings only for the cold-cache trigger, and only once measured;
- ship a replay simulator (#74) so users calibrate thresholds on their own data.

## Rejected alternatives

- **Percentage-of-window thresholds.** On a 1M window, 60% is 600k, almost
  three times the measured optimum.
- **Forced early relay with a warm cache.** Measured between -4.6% and +1.1%,
  no reliable gain.
- **Claiming in-session replace is cheaper.** It is an inference, not a
  measurement; spike #63 decides it.

## Consequences

- The relay specs in #63 to #71 are amended by the cost model.
- Thresholds are starting values until the replay tool and quality pilot (#74)
  run.
- This ADR moves to accepted, with an amendment, when the relay ships.

## Amendment (2026-11-26): cold trigger as a hook, capsule across /clear

The relay shipped (rc.6 to rc.9), so this ADR is accepted. Two changes:

- **The cold-cache trigger advises instead of compacting.** `UserPromptSubmit`
  cannot compact (P3), but it can block. `aval hook relay-prompt` reads exact
  tokens and the last turn time from the transcript: cold cache (idle > 1 h)
  and >= `ColdMinTokens` blocks the prompt and asks for `/clear`; warm and
  >= `SoftTokens` adds a warning; resending the same prompt within 2 minutes
  passes. It fails open and is silent unless `AVAL_RELAY=1`. The 1 h TTL is
  assumed: the hook input carries no TTL.
- **The capsule survives /clear.** `SessionEnd(reason=clear)` stores the
  capsule plus the last assistant reply, keyed by working directory and the
  Claude Code process that survives /clear (relay-autoclear T2; the old
  cwd-only key is still read); `SessionStart(clear)` injects it once, within
  24 hours.
- **Exact tokens come from the transcript** (`input + cache_creation +
  cache_read` per assistant turn), also exposed as `aval context floor`.

## Amendment (2026-11-26): boundary trigger, auto-clear without /clear

The goal of `odd/tasks/relay-autoclear.md` is that the person never types
`/clear`. A second trigger joins the cold-cache advisor:

- **Boundary trigger.** `aval relay boundary` (policy in `internal/relay`,
  pure) answers `clear` when the last main-thread turn ended on a natural
  boundary and the context is worth clearing: a successful `git commit` Bash
  call, or an Edit/Write that turned a `- [ ]` of an `odd/tasks/*.md` plan into
  `- [x]`, with at least `BoundaryTokens` in context (provisional 100k, to be
  calibrated; `AVAL_RELAY_BOUNDARY_TOKENS` overrides it). Everything else, an
  error, `AVAL_RELAY` other than 1, a paused repository, or a relay in the last
  minute, answers `none`: a boundary never clears on a guess.
- **Why `turn.complete`.** Spikes (autoclear T0, #63 S6) showed the host refuses
  `$.command.run clear` and `$.prompt.submit` from any event before the turn
  ends, and a clear from `turn.start` runs after the turn on the old context.
  Only `turn.complete` can clear and then start a new turn. The mod shapes the
  last turn from `$.session.messages` (it has no transcript path) and sends it
  to aval; the decision stays in Go.
- **Why the reply is shown again.** A clear from `turn.complete` wipes the last
  reply from the screen and scrollback (T0 Q2). The prompt the mod submits
  carries the reply (redacted, capped at 4000 bytes) so the person still reads
  it, and ends with "Reply only: relayed." so the model spends no real turn.
  The capsule is not in that prompt: `SessionEnd(clear)` stores it and
  `SessionStart(clear)` injects it, as for a manual `/clear`.
- **The cold path is unchanged.** A blocked `UserPromptSubmit` never produces
  `turn.complete` (T0 Q1) and a clear from `prompt.submit` is refused, so the
  mod cannot clear and resubmit a blocked prompt. The advisor keeps asking the
  person for `/clear`; the boundary trigger covers the warm, working case.

## Amendment (2026-12-07): compact trigger at the turn boundary, Windows owner

- **Compact trigger.** When a turn ends and no boundary clear follows, the mod
  sends `aval relay compact` a `measure` envelope (the exact usage and the
  messages, only from 50k tokens up, a payload guard and not a threshold). The
  core answers `relay` or `none` with the same policy and brakes as for a
  compaction; on `relay` the mod calls `$.session.compact()` and its own
  `session.compact` hook answers, trigger `plugin`. The call is refused in a
  headless session and mid-turn, and a refusal leaves the context to Claude
  Code. **Unverified:** spike S1 `plugin` needs a logged-in interactive
  session and has not run; the trigger is shipped on the documented API alone.
- **Subagents stay native.** The subagent capsule is not built: v0.3.1 left a
  subagent's compaction to Claude Code, and the S1 `agentId` spike has not run.
- **Windows owner.** The process that survives `/clear` is found with a
  toolhelp snapshot on Windows (`ps` elsewhere). Only the `windows-latest` CI
  job runs it; the mod's exec form and the hooks sync were already argv-based.

## Amendment (2026-12-07): unverified manual checks of #65 move to a follow-up

Owner decision, 2026-12-07: whatever cannot be verified on the agent machine is
split into a follow-up issue, the gap is recorded here, and #65 closes. All of
#65's code is merged. These checks need a logged-in interactive session or a
Windows machine and have **not run**; nothing below is a claim that they pass.

- **S1 `plugin`** (unverified): `$.session.compact()` from `turn.complete` in an
  interactive session. The trigger ships on the documented API alone, as the
  amendment above says. A refusal leaves compaction to Claude Code.
- **S2** (unverified): the TUI after a mod answer, and whether `$.ui.log`,
  `$.ui.toast` and `$.ui.notify` show (`notify` reporting `isSent:false` is
  unknown). The OS-notifier fallback of #66 stays unbuilt until S2 reports.
- **S4** (unverified): background shells, monitors and crons surviving a relay.
  The "nothing restarts" design is the only evidence.
- **S7** (unverified): the Windows smoke. Only the `windows-latest` CI job
  runs `proc_windows_test.go`.
- **Release dry-run**: not split out. It runs as part of the v0.4.0 release, which ships the v0.6.1 milestone.
- **S1 `agentId`**: no longer needed. Subagents keep native compaction (owner,
  2026-12-07).

The exact steps for S1 `plugin`, S2, S4 and S7 are in follow-up issue #321. Each
result lands there, and a gap becomes a further dated amendment.

## Amendment (2026-12-07): S1 `plugin` failed; the trigger measured the wrong window

Spike S1 `plugin` (#321) ran in an interactive session: a turn that ended at
about 145k with a 233k compaction window did not compact, and `aval relay log`
showed nothing. The mod swallowed every `$.session.compact()` error and dropped
the measure answer, so the cause was invisible. Fix issue #344.

- **Cause, found in the documented API.** `$.session.usage().context.window`
  exists under that name, but it is the model's window; the window Claude Code
  compacts against is `context.breakdown.rawMaxTokens`, which `usage({ breakdown })`
  returns. With a 1M model window, 145k is 14% and the policy answers `none`
  (the S1 policy table shows `none` at 1,000,000). This is the likely cause and
  is unverified live. The mod now sends `rawMaxTokens`, and the model window
  when the breakdown has none.
- **Second hypothesis stays open.** The docs say `$.session.compact()` rejects
  while a turn runs and do not say whether `turn.complete` counts as running.
  The mod now reports a rejection or a `{ skip }` to `aval relay compact` as a
  `compact_refused` event.
- **Visible failure.** `aval relay compact` appends a line to `metrics.jsonl`
  for every measure answer, with the window it read, and for every refusal, so
  `aval relay log` shows both. With `AVAL_RELAY` other than 1 the mod still
  starts no process (ADR 0007).

S1 `plugin` must be rerun by the owner: `aval sync`, open a new session, end a
turn above about 60% of the window with no commit, then `aval relay log`.

## Amendment (2026-12-08): S1 `plugin` rerun, S2 and S4 results; S7 and the runtime spikes close unrun

S1 `plugin`, S2 and S4 were rerun in an interactive session with a 233k
compaction window (#321).

- **S1 `plugin`: the trigger fires, the replace does not.**
  - At 148,565 tokens the measure answered `relay`.
  - `$.session.compact()` from `turn.complete` was accepted: `aval relay log`
    has no `refused:` line.
  - Claude Code then wrote its native summary, which took 47 s.
    `aval hook relay-precompact` steered it, and the SessionStart `compact`
    hook put the capsule back. The next measure read 66,870 tokens.
  - `aval relay log` has no replace entry.
  - **Hypothesis**, unverified: the mod's `session.compact` hook forwards
    trigger `plugin`, and `relay.Handle` passes that trigger through
    (`TestProtocol_OnlyAutoAndManualAreRelayed`). If so, the 2026-12-07
    amendment's statement that this hook answers does not hold yet.
  - `aval relay compact` journals only replace answers among compact events,
    so the log cannot confirm the cause. Fix issue #348.
- **S2: partial.**
  - The mod makes no `$.ui` call, so the `$.ui.log`, `$.ui.toast` and
    `$.ui.notify` checks do not apply.
  - The OS notification from `aval relay notify` comes only after a replace,
    and it did not show.
  - The session kept taking input after the compaction. Its visual state was
    not recorded.
- **S4: pass.** A background shell, a file monitor and a session cron all kept
  running across the compaction:
  - the shell's 20 s ticks show no gap over 25 s;
  - the monitor reported a later probe;
  - the cron ticked twice after the compaction.
- **S7 and the runtime spikes close unrun.** Owner decision, 2026-12-08.
  - S7 needs a Windows machine.
  - P1, P2, O1, H1, G1, G2, U1, M1, Q1 and A1 need runtimes or logins that the
    owner machine does not have. The agent installs and logs into nothing
    (owner, 2026-12-07).
  - #347 closes with each spike recorded as not run.
  - Those runtimes stay at the floor tier: `SpikeNotRun` in
    `internal/relay/runtime`, `Verified` false in
    `internal/relay/runtime/hookdialect`.
  - A1 did not run, so the `aval acp` proxy is neither confirmed nor removed
    (criterion of #70).

## Amendment (2026-12-08): the mod's own compaction is relayed (#348)

The S1 hypothesis holds. The mods API types define `SessionCompactTrigger` as
`'manual' | 'auto' | 'plugin' | 'precompute'`, and `$.session.compact()` fires
`session.compact` with trigger `plugin`. `relay.Handle` passed that through.

- The mod sets a mark while the `$.session.compact()` it started in
  `compactIfDue` is pending. Its `session.compact` hook then forwards trigger
  `relay` instead of `plugin` (`compactTrigger` in `logic.js`).
- `relay.Handle` answers trigger `relay` like `auto` and `manual`, with the
  same policy and brakes. `plugin` from another mod, `precompute`, a clear and
  an empty trigger still pass through.
- `aval relay compact` journals every `compact` answer other than replace,
  with its action and reason, so `aval relay log` shows why a compaction ran
  natively.

Unverified until the owner reruns S1 as in #321: a replace entry in
`aval relay log`, then the "Relayed …" OS notification.
