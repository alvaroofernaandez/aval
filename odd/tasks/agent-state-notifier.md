# agent-state-notifier: agent state transitions, spend and a notifier for the desktop

Issue: #215 (v0.5.0 · 06). Closes #215. Builds on #13 (socket API, `agent.state`), #29 (`aval usage`), #46 (the `run.Notifier` port).

Why: the desktop agent list needs to know what each agent just did, how much it
spent, and who to look at first; and the person must hear about a blocked or
finished agent with no window open.

## Behaviour

- **Package** `internal/core/agentstate` (imports only `core/run` for the `Notifier` port, ADR 0002 `core/*`):
  - `Tracker`: records each OSC 7501 state with its time, returns the `Transition` (from, to, at) and lists agents by urgency: blocked, error, done, working, idle; ties: longest in that state first, then id.
  - `Config` and `ParseConfig`: strict `notify.toml` (`[sound] enabled/blocked/done`, `[dnd] start/end`); an invalid key or value fails with a `*KeyError` naming the key. Default: sounds off.
  - `Dispatcher`: on a transition to `blocked` or `done`, and only when no client window is focused and outside do-not-disturb hours, it notifies and plays the sound (if enabled) in a goroutine. It never blocks the caller.
- **Notifier port**: reuse `run.Notifier` from #46 (`Notify(text) error`); a small `Sounder` port next to it. Adapters live in `cmd/aval` (they reuse `relay/adapter/notify.Plan`, which `core/*` cannot import): `macos`, `linux` (notify-send, the D-Bus front end), `osc` (OSC 9). Each starts its process under a 200 ms deadline and returns nil when unavailable.
- **Protocol** (`docs/core-protocol.md`): `agent.state` gains `from`, `at`, `spend_usd`; new methods `agents` (urgency-ordered list with spend) and `focus` (a client reports its window focus; core stays quiet while any connected client is focused; a closed connection is unfocused).
- **Spend**: `api.Options.Spend(cwd, since)` is filled in `cmd/aval` from `usage.Read` (entries of the terminal's cwd since it started), cached a few seconds.
- **Config**: `config/aval/notify.toml` documented default; read from `$XDG_CONFIG_HOME/aval/notify.toml` by `aval ctl serve`.

## Tests (RED first)

- Tracker: `working` then `blocked` lists the blocked agent first.
- Dispatcher with recording doubles: fires only on blocked/done, not when focused, not in DND, not blocking, no sound by default.
- ParseConfig: default has no sound; bad key/value errors name the key.
- Adapters: recording runner; unavailable tool degrades to nil; deadline is 200 ms.
- API: events carry from/at/spend; `agents` order; `focus` gates the notifier.

## Out of scope

The desktop view, mobile notifications (#39), states beyond OSC 7501.
