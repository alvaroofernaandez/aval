# Relay: replace the context on a mod-started compaction (#348)

Why: in the S1 rerun (#321, 2026-12-08) the mod's `$.session.compact()` was accepted, but the
compaction ran natively and `aval relay log` had no replace entry. The mods API types
(`SessionCompactTrigger = 'manual' | 'auto' | 'plugin' | 'precompute'`; `$.session.compact()`
fires `session.compact` with trigger `plugin`) show the cause: `relay.Handle` answers
passthrough/`trigger` for every trigger other than `auto` and `manual`
(`internal/relay/protocol.go:107`).

Decisions:
- The mod marks only the compaction `compactIfDue` starts: it forwards trigger `relay` instead
  of `plugin` while its own `$.session.compact()` is pending. Another plugin's compaction and a
  `precompute` still pass through. Rejected: relaying every `plugin` trigger (another mod's
  compaction would be replaced by aval's capsule without being asked).
- `relay.Handle` answers `relay` like `auto` and `manual`; the policy and brakes are unchanged.
- `compactAnswer` journals every `compact` answer other than replace (action, reason, trigger),
  so a passthrough or a steer shows in `aval relay log`. Replace keeps `recordRelay`.

## T1 core: relay the mod's mark (Go)
- [ ] RED: `TestProtocol_ModCompactionIsRelayed` in `internal/relay/protocol_test.go`
- [ ] GREEN: `protocol.go` accepts trigger `relay`; `TestProtocol_OnlyAutoAndManualAreRelayed` keeps `""`, `plugin`, `clear`

## T2 journal: every compact answer (Go)
- [ ] RED: a `cmd/aval` test: a passthrough compact answer appends one metric with action and reason
- [ ] GREEN: `cmd/aval/relay.go` `compactAnswer`

## T3 mod: mark the compaction compactIfDue starts (JS)
- [ ] RED: `logic.test.js`: `compactTrigger` maps `plugin` to `relay` only while the mod's own compaction is pending
- [ ] GREEN: `logic.js` + `register.js`

## T4 docs: ADR 0005 amendment (no test: docs)

Verification: `go test ./internal/relay/... ./cmd/aval/ ./tests/ -run 'Relay|Protocol'`; owner
S1 rerun as in #321 (interactive session, not runnable here).
