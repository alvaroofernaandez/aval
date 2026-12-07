# Relay: Codex early trigger (#323, part of)

Owner decision 2026-12-07: while the relay is on, aval writes
`model_auto_compact_token_limit` into `~/.codex/config.toml`; relay off removes it.

## Design

- Relay on for Codex = the aval relay hook entries are in `~/.codex/hooks.json`
  (the same gate `aval relay enable` uses to install them).
- Value = `Policy.Hard(window)`, the relay's own hard threshold for the window
  (`capped(HardTokens, HardPct, window)`). Window = the default model's 258400
  (spike C1, `info.model_context_window`); it cannot be known at sync time.
  So 155040 with the default policy. `AVAL_RELAY_HARD_TOKENS` is honoured.
- Ownership: a trailing marker comment `# aval-relay` on the line aval writes.
  Self-contained, survives a reinstall, visible to the user, needs no state file.
  A top-level key without the marker is the user's: never touched, doctor reports
  `early-trigger-user` information, exit 0. Relay off removes only the marked line.
- Where it runs: `aval relay enable|disable` (immediate) and `aval sync` (all
  three txsync call sites, via one cmd-layer wrapper, not on dry-run).
- Idempotent: same input, same bytes.
- Doctor: codex has `EarlyTrigger: true`, so no "no-early-trigger" line for it.

## Steps (TDD)

1. `Policy.Hard` + hookdialect limit editing (pure) tests, then code.
2. Wire enable/disable and sync; sync tests with temp HOME.
3. Doctor information line + i18n; update doctor test.
4. Docs.
