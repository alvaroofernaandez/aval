# Relay hook dialect (#69): aval hook relay <runtime> <event>

Goal: ten runtimes that cannot replace their context but run shell-command
hooks (JSON on stdin and stdout) get the capsule re-injected after their own
compaction (T1, "weak" where aval cannot steer the summary). One entry point,
one dialect table per runtime, one transcript reader per runtime.

Spec: issue #69. Built on #64 (protocol, tiers, capsule) and #67 (floor).
Siblings #68 and #70 run in parallel; this plan touches only
`internal/relay/runtime/hookdialect`, `internal/relay/adapter/transcript`,
`cmd/aval/relay_dialect*.go` and the sync wiring.

## Decisions

- D1. `internal/relay/runtime/hookdialect` is pure (imports `internal/relay`
  only): per runtime an event map, the input keys, the output shape, the
  capability vector and the config install plan. No I/O.
- D2. `internal/relay/adapter/transcript` reads each runtime's transcript
  from a byte offset (`Since`), so the hot path never rescans a session.
- D3. `relay.TierOf` is not changed. A weak-T1 runtime carries
  `CompactionSteer` plus `Inject` and a `Weak` flag; a spike that did not run
  leaves `Verified` false, so its tier is `Degrade(ProbeSteer)`, which is T3.
- D4. A stop or prompt hook injects once per epoch: the compaction hook notes
  a pending injection (`statefs.NoteBlock`), the next hook takes it
  (`TakeBlock`). A second take finds nothing (A8).
- D5. A visible capsule starts with `relay.CapsuleHeader`, a fixed one-line
  marker (A9). A relay refused by the brakes injects nothing (A3).
- D6. The relay is opt-in: only `aval relay enable` turns it on. The hook
  never reads config (hot path), so opt-in is enforced at install time: U3
  writes a runtime's hook config only while the relay is enabled and removes
  it on disable. `AVAL_RELAY=0` and a paused repo still silence the hook.
- D7. Config install is `aval sync`: marked, idempotent merge into each
  runtime's hook file, only when the runtime's config directory exists and the relay is enabled, never
  touching entries without the aval marker.
- D8. Spikes that need an uninstalled runtime are "not run"; that runtime is
  committed at T3 (floor) until the owner runs it.

## Work units (chained PRs, 400 lines each at most)

- U1 core T1-weak case, hookdialect (Codex, Qwen), `aval hook relay`,
  one-shot and brake tests.
- U2 the other eight dialects and their transcript readers.
- U3 config install plans in `aval sync` (JSON, TOML block, Windows), doctor
  honest limit, spike record, docs.

## Tasks

- [x] U1 RED TestDialect_Codex_SessionStartCompactInjectsCapsule
- [x] U1 TestDialect_TierFollowsTheSpike (replaces the TierOf change)
- [x] U1 A2, A3, A4, A9 tests (A8 one-shot lands with the Stop-hook runtimes in U2)
- [ ] U2 TestDialect_* per runtime, TestTranscript_Since_*
- [ ] U3 TestSync_HookConfig_* (idempotent, Windows), TestDoctor_NoEarlyTrigger
- [ ] Spikes C1 and G2 on the installed codex and gemini; the rest not run
- [ ] Gates: gofmt, vet (+windows), go test ./..., Architecture
