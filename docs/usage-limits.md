# Usage limits per provider

The `usage` method of [aval core](core-protocol.md) returns, for each provider in use,
its spend and tokens in the 7-day window and the share of its weekly limit. It is the
same report `aval usage --json` prints (`week_7d`), cut by provider: one code path
(`usage.Build`), not a second implementation. A limit is never estimated: when a
provider exposes none, `share_percent` is `null` (n/a) and `limit_source` is `none`.

`spend_usd` follows `aval usage`: dollars appear only under `usage.billing = api` and
only when something in the window is priced; otherwise it is `null`.

## Where each provider's weekly limit comes from

| Provider (`provider`) | Source of the weekly share | `limit_source` | Checked |
| --- | --- | --- | --- |
| Claude Code (`claude`) | `rate_limits.seven_day.used_percentage` that the status line persists in `rate-limits.json` (#129); a reading older than 7 days is dropped | `status_line` | 2026-12-08, against the committed fixture (`cmd/aval/usage_core_unix_test.go`) and a local run of the installed `aval usage --json` (Claude Code 2.1.339), which printed a non-null `week_7d.share_percent`; the account itself was not queried |
| Pi (`pi`) | none: its transcripts carry cost and tokens, no limit | `none` | 2026-12-08, by reading the transcript parser (`internal/agent/usage/pi.go`); UNVERIFIED live: `pi` is not installed on the machine checked |
| Codex (`codex`) | `rate_limits.secondary` (`window_minutes` 10080, `used_percent`) of the last `token_count` event in its local session files (`$CODEX_HOME/sessions`, default `~/.codex/sessions`); codex-cli 0.155.1. A missing `secondary`, another window or a week that already reset (`resets_at`) is n/a | `session_file` | 2026-12-08, by reading one local session file (field names and numbers only) and the committed fixtures (`internal/agent/usage/testdata/codex`, `cmd/aval/usage_core_unix_test.go`). `aval usage --json` prints the same value as `week_7d.provider_shares.codex`. Codex tokens and spend are not read: its row has 0 tokens. UNVERIFIED: that the field is stable across versions and plans, and against a live Codex account |
| Gemini CLI (`gemini`) | none found: `gemini --help` (0.34.0) lists no usage or limit option and its local state has no limit key | `none` | 2026-12-08, UNVERIFIED live: an authenticated session was not run |

Claude Code, Pi and Codex appear in the `usage` result: Claude Code and Pi from their
transcripts, Codex only when its weekly limit can be read. The Gemini row documents a
source, not a reading. A source other than `none` is wired only after its field is
read from a real file; a check against a live account is recorded in the Checked
column, or marked UNVERIFIED.
