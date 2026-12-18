# Hub read fields (#465)

The hub reads give aval-desktop #47 and #48 what their pages hide today: the
guard preset, protected paths, allow-list and last deny; secret states; backup
size and paths; and the sandbox list.

Three chained PRs: `feat/hub-fields-01` > `-02` > `-03`.
Worktree `.claude/worktrees/hub-fields`.

## Design

- `guard.Status(cwd, o)` returns the rule levels plus `Preset` (the preset whose
  `PresetLevels` equal the global layer's levels, "" when none),
  `Protected` (`{Glob, Layer}` per `protect` line of the global and project
  policy) and `Allowed` (the allow-list). `guard.Levels` stays for its callers.
- The last deny is read in `cmd/aval`: `guard.ParseDenied` on the file at
  `guard.LastDenyPath`, its mtime as `time`.
- `api.Hub.GuardLevels` returns the whole `api.GuardLevels`; the handler keeps
  `rules` non-nil. `protected` and `allowed` are absent when empty or
  unreadable; `preset` and `last` are absent when there is none.
- `secrets.ls {cwd?}`: `secrets.States(entries, names)` in `internal/core/secrets`
  gives pending, stored, missing, unused; the TUI uses the same function.
- `backups.ls` rows: `size` (bytes of the saved copies), `paths` (manifest
  entries); a legacy run leaves both absent.
- `dev.ls`: `devmode.List`, through `api.Hub.Sandboxes`.

## Tasks

- [x] **T1** (PR 1) `guard.levels`: preset, protected, allowed, last + docs row
- [x] **T2** (PR 2) `secrets.ls`: entries with states, shared with the TUI + docs row
- [x] **T3** (PR 3) `backups.ls` size and paths, `dev.ls` + docs rows

## Out of scope

The agent and folder of the last deny, the agent that requested a secret,
secret last use and code usage, `aval guard why`, sandbox date and size, any
write over the protocol.
