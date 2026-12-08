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
| Claude Code (`claude`) | `rate_limits.seven_day.used_percentage` that the status line persists in `rate-limits.json` (#129); a reading older than 7 days is dropped | `status_line` | 2026-12-08, against the committed fixture (`cmd/aval/usage_core_unix_test.go`); not against a live account |
| Pi (`pi`) | none: its transcripts carry cost and tokens, no limit | `none` | 2026-12-08, by reading the transcript parser (`internal/agent/usage/pi.go`); not against a live account |

Other providers are not read by `aval usage` today, so they have no row. A provider gets
a row here, and a source other than `none`, only after its limit is checked against a
live run.
