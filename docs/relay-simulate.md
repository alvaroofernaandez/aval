# Relay simulator

`aval relay simulate` replays your local Claude Code transcripts against relay policies and prices each one, so you can pick `AVAL_RELAY_HARD_TOKENS` and `AVAL_RELAY_COLD_MIN_TOKENS` from your own sessions. It only reads the transcripts, never touches the network, changes no setting, and no hook or status line loads it.

```bash
aval relay simulate                                   # last 14 days, the default rows
aval relay simulate --since 30d --until 22d           # a window, by transcript write time
aval relay simulate --sweep hard,coldmin              # search both thresholds
aval relay simulate --hard 217k --baseline native@217k --json
```

| Flag | Meaning |
| --- | --- |
| `--since`, `--until` | Transcripts written in this window (`12h`, `30d`, `4w`). Default `14d` to `0h`. |
| `--project X` | Only project folders whose name contains `X`. |
| `--root <dir>` | Read this folder instead of the Claude Code ones. |
| `--hard`, `--cold-min` | `HardTokens` and `ColdMinTokens` of the relay rows (`200k` or `200000`). |
| `--compact-at 217k,267k` | Native compaction points to compare. |
| `--floor N` | Tokens a fresh context holds. Default: the first request of each session. |
| `--sweep hard,coldmin` | Search a grid; reports the best value and whether its interval excludes 0. |
| `--baseline <row>` | The row every change and interval is measured against. Default `recorded`. |
| `--seed N`, `--json` | Bootstrap seed (default 1); machine-readable output. |

## What it models

- **Streams.** One per transcript file and sub-agent; a message that appears on several lines counts once.
- **Cache.** The lifetime (1 hour or 5 minutes) comes from each session's own cache writes and is never assumed; a session with no write has an unknown lifetime and is never treated as cold, like `Decide`. A warm request reads the previous context and writes its growth; a cold, first or shrunk one writes it whole.
- **Relay.** The decision is `relay.Policy.Decide` on the next request's context, the cache age and lifetime. The context after a relay is the floor, the capsule and the tail; the note costs no model call.
- **Native compaction.** At the chosen size it pays a summary call (8k output) and keeps the floor plus 20k.
- **Prices.** The table of `aval usage`; a model it does not list is counted as unpriced and left out.
- **Interval.** 1,000 paired resamples over sessions; percentile 2.5 and 97.5.

## Limits

- Claude Code transcripts only, and only usage numbers and times: the work after a relay is assumed to be the same work.
- Quality is not measured; see [the pilot protocol](relay-pilot.md).
- Whether an in-session replace keeps the prefix cached is unmeasured (spike E2 of #63), so the default charges a relay a full rewrite.
- A recorded compaction is replayed only for strategies that had not already freed the context.
