# Relay: turn-boundary compact trigger and Windows owner lookup (#65)

Why: #65 still lacks the turn-boundary `$.session.compact()` trigger (needs spike S1 `plugin`,
interactive only), the subagent capsule (S1 `agentId`) and Windows. S1 could not run (the
spike needs a logged-in interactive Claude Code; a temp HOME has no login and logging in is out
of scope), so the trigger ships marked UNVERIFIED and degrades to native compaction.

Decisions:
- The trigger asks the existing Go core: a `measure` envelope to `aval relay compact`; the core
  answers `relay` (policy + brakes) or none. No new Go policy.
- From `turn.complete` only (compact is refused mid-turn, spike #63), main thread only, after the
  boundary clear had its chance. Held with waitUntil; a refusal (headless) is swallowed.
- Subagent capsule: NOT built. v0.3.1 decided subagents compact natively (a capsule built for the
  main session replaced a helper's context); reversing it needs the owner's call and S1 `agentId`.
- Windows: the mod already uses argv form, sync already writes exec-form hooks. The gap is
  `facts.OwnerID`, which walks parents with `ps`; on Windows it returned "" (capsule keyed by
  cwd only). Add a toolhelp-snapshot lookup behind a build tag. Verified only by vet and CI.

## T1 measure envelope (JS)
- [ ] RED: logic test for measureEnvelope; handler test: turn.complete over threshold calls compact once
- [ ] GREEN: logic.js + register.js

## T2 Windows owner lookup
- [ ] RED: windows-tagged test (CI only); split proc.go by build tag
- [ ] GREEN: proc_windows.go

## T3 docs: ADR 0005 note
