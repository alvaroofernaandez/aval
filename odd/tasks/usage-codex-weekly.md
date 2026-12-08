# Plan: Codex weekly limit in the usage method (#395, AC-1 and AC-2)

## Behaviour

- `usage.ReadCodexWeek(dir, now)` scans the Codex session files (`*.jsonl`, in path
  order, so dated folders are chronological). The last `token_count` event decides:
  its `rate_limits.secondary.used_percent` is the weekly share only when
  `window_minutes` is 10080 and `resets_at` is still in the future. Anything else is
  `nil` (n/a). A limit is never estimated and never taken from an older event.
- Sessions dir: `$CODEX_HOME/sessions`, default `~/.codex/sessions`.
- `usage` core method: a `codex` row (tokens 0, aval reads no Codex tokens yet) with
  `share_percent` and `limit_source: session_file`.
- `aval usage --json` prints the same value as `week_7d.provider_shares.codex` (subscription).

## Tasks and acceptance criteria

1. Reader (unit): `internal/agent/usage/codex_test.go` covers AC-1 (share read) and
   AC-2 (no `secondary`, other window, expired, latest event without it, missing dir).
2. Wire into core + CLI: `cmd/aval/usage_core_unix_test.go` covers AC-1 (core row and
   `aval usage --json` agree) and AC-2 (n/a through the method).
3. Docs: Codex row of `docs/usage-limits.md` (no test: documentation; the docs guards run).
4. Cleanup: remove the `var _ = fmt.Sprint` / `runtime.GOOS` placeholders in
   `cmd/aval/usage_core_unix.go` (deletion, no new test).

## Out of scope

AC-3 live checks (owner). Codex token counts and spend.

## Verification

`go test ./cmd/aval ./internal/agent/usage ./internal/core/...`, gofmt, vet,
`GOOS=windows go build ./...`, `aval dev docs --write` clean tree.
