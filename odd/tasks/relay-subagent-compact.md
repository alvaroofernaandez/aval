# Relay: subagent compactions

Why: the relay mod handled `session.compact` of a subagent (event with `agentId`) as the main
session's. It read the main thread's usage (a subagent at 203875 tokens was logged as 58523),
replaced the subagent's context with a capsule built for the main session, and set the shared
`commitPending`, so the "after" came from the main thread's next measure. Subagents and the
main session share one session id, one chain and one commitPending. Only `turn.complete`
had an agentId guard. Evidence: metrics.jsonl at 2026-11-28 23:28:40 matches a compact_boundary
(preTokens 203875) in a subagent transcript.

Decisions (owner approved the fix and a patch release, v0.3.1):
- A subagent compaction is native: the mod returns next(e), calls no `aval relay`, touches no state.
- The same guard goes on every other `$.session.*` handler that shares the main state.
- Boundary clears are logged to metrics.jsonl (trigger boundary, action clear). Not journalled:
  a journal entry of the last minute makes SessionStart think the mod replaced the context and
  skip the handoff capsule a boundary clear depends on (claudehook Relayed).
- Handle gates compact on the reading like Decide gates measure: gain under MinFreedTokens, or a
  reading below the messages it must have produced, never answers replace.

## T1 mod guard
- [ ] RED: register-level test: compact with agentId calls no process and returns next(e)
- [ ] GREEN: guard in register.js; sibling handlers audited

## T2 boundary log
- [ ] RED: Go test: a clear appends a boundary/clear metric; none appends nothing
- [ ] GREEN: relayBoundary records it

## T3 reading gate in Handle
- [ ] RED: Go test: small gain and inconsistent reading do not replace
- [ ] GREEN: gate in protocol.go

## T4 ship
- [ ] `aval dev check`, PR, merge on green, issue #65 comment
- [ ] release v0.3.1 notes (EN, ES), changelog, tag, verify body, install, sync, doctor
