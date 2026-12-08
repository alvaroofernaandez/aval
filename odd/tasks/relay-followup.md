# Relay follow-up: the code left over from #71 and #74 (issue #393)

Why: #393 collects the relay criteria that were not met when #71 and #74 closed. This plan covers the ones code or local evidence can meet. Out of scope, owner only: AC-1 live checks, AC-8 quality pilot, AC-9 changes to #64's defaults.

Branches chain from `main`: `feat/relay-followup-01-calibration`, `-02-note`, `-03-quality`, `-04-evidence`. Each PR says `Part of #393`; the last lists what is left.

## Verified facts

- PreCompact input: `session_id`, `transcript_path`, `cwd`, `hook_event_name`, `trigger` (`manual` or `auto`), `custom_instructions` (Claude Code hooks docs, read through Context7 on 2026-12-08). It fires before a native compaction, when the transcript still holds the whole context.
- SessionStart `source` is `compact` after a compaction. For `resume` and `fork` it also carries `prompt_cache_likely_expired` (Claude Code 2.1.251 or later): a runtime estimate, not a proof, and not a relay decision point.
- The mod's `compact` envelope carries `usage.tokens` (exact) but no floor, so the estimate cannot be rebuilt there; the PreCompact transcript can.
- Unverified: whether the transcript marks a mod replace. `isCompactSummary` is "seen on 2.1.331" (`claudehook`); the capsule user message is detected by `relay.CapsuleFirst`.

## Tasks

### T1 Calibration writer (AC-3), PR 01

PreCompact reads the transcript once more: floor = first main-thread turn's tokens, estimate = floor + bytes of the lines between the first and last main-thread turns / 1.75, exact = the last main-thread turn's tokens, model = its `message.model`. The ratio exact/estimate feeds `Estimator.Calibrate` and is stored in `calibration.json`, which `aval relay doctor` already reads for drift. No config read, no exec, no network; a failure never changes the hook output.

- [ ] RED `TestObserve_*`, `TestPreCompact_WritesCalibration`, `TestRelayHook_PreCompactCalibratesStore` (temp HOME), doctor drift after a write.

### T2 cold-cache stays reserved (AC-4), PR 01

Nothing aval holds proves a cold cache at a relay: the prompt hook assumes a one-hour lifetime and only advises; the mods API has no TTL. Reason recorded in `odd/tasks/relay.md`. Docs only, no test.

### T3 Note on the next capsule (AC-6), PR 02

`answerWith` reads the note of `req.SessionID`, applies `relay.NoteSkip`, and sets `Capsule.Note`.

- [ ] RED `TestCompact_AttachesEpochNote`, `TestCompact_NoNoteLeavesCapsuleUnchanged`, `TestCompact_StaleNoteIsDropped`.

### T4 Post-relay quality proxies (AC-5), PR 03

A transcript pass finds the last relay boundary (`isCompactSummary` or a capsule message), takes the first 5 main-thread tool calls after it, and counts Read calls of files read or edited before it and Bash commands already run. PreCompact and SessionEnd append a `quality` metric; `aval relay log` prints it.

- [ ] RED `TestQuality_*`, `TestRelayLog_ShowsQuality`.

### T5 Evidence (AC-7, AC-2), PR 04

Run `aval relay simulate` read-only on the local week and record aggregates in `odd/tasks/relay-cost-model.md`. AC-2: `odd/tasks/relay.md` does not define E1's procedure (it lives in an external spike directory), so it is left. Docs only.

## Acceptance criteria to tests

| AC | Test |
| --- | --- |
| AC-3 | T1 tests; `go test ./internal/relay/... ./cmd/aval/` |
| AC-4 | recorded in relay.md |
| AC-6 | T3 tests |
| AC-5 | T4 tests |
| AC-7 | local evidence in relay-cost-model.md |
