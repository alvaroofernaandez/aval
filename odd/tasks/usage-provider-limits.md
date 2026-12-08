# Plan: usage provider limits (#221 remainder)

## State found

PR #363 already merged the `usage` core method (`coreUsage`, `api.ProviderUsage`),
the conformance case `usage-na.json` and `docs/usage-limits.md` with two rows
(Claude Code, Pi). The method returns `n/a` (`null`, `limit_source: none`) where a
provider exposes nothing. What is left of #221 is AC-1 completeness: the table has
no row for the other providers aval supports (Codex, Gemini) and Claude Code is
not checked against a live run.

## Task 1: complete the source table (docs only, no new test)

Checked on 2026-12-08, read-only on this machine:
- Codex (codex-cli 0.155.1): local rollout files under the Codex sessions folder
  carry `rate_limits.secondary` with `window_minutes: 10080` (weekly) and
  `used_percent` in `token_count` events. Source exists; aval does not read it yet.
- Gemini CLI (0.34.0): `--help` lists no usage or limit option; no limit key found
  in its local state. UNVERIFIED live (needs an authenticated session).
- Claude Code (2.1.339): `--help` shows no limit output; the weekly share is the
  status line payload `rate_limits` (#129). Live run left to the owner.

AC mapping:
- AC-1 (table with dates): `docs/usage-limits.md`, guarded by `tests/` docs checks.
- AC-2, AC-3, AC-4: already covered by `cmd/aval/usage_core_unix_test.go`
  (`TestCoreUsageAgreesWithUsageJSONOnTheWeeklyShare`,
  `TestCoreUsageGivesNAToAProviderWithNoExposedLimit`,
  `TestCoreUsageAgreesWithUsageJSONOnSpendAndTokens`) and
  `internal/core/api/usage_test.go`.

No test is needed for Task 1: documentation only. A Codex reader would be new
behaviour (its own issue, RED first); it is out of scope here.

## Verification

`go test ./tests/ -run 'Readme|Docs|ADR|Changelog|AgentsMD|Budget'`, gofmt, vet,
`GOOS=windows go build ./...`.
