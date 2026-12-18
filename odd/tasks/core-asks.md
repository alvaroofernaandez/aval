# Core asks from aval-desktop (relay.log, #474, #475, #419)

What aval-desktop asked of core after its hub and agent-form chains, then the
last code-only issue of v0.9.0's core side. One PR per task, each off `main`.
Worktree `.claude/worktrees/core-asks`.

## Design

- **relay.log {cwd?}** (desktop #49): `api.Hub.RelayLog(cwd)` returns the rows
  `aval relay log --json` prints. With cwd, only rows whose `repo` is the relay
  root of cwd (`relayRootOf`); without, every row. Never nil: `[]`.
- **#474**: the Spawner gets the terminal's extra environment, and core sets
  `AVAL_TERMINAL=<id>` in every terminal it starts. `ui.show` takes an optional
  `terminal`; genui sends `$AVAL_TERMINAL`. Core keeps it only while that
  terminal is live, so `ui.shown` and `ui.ls` carry it or omit it. Same-user
  socket: the caller can name any of its own terminals, which is no new power.
- **#475**: `aval secrets set` reads with `term.ReadPassword` when stdin is a
  terminal (echo off, restored on return, cross-platform via
  `charmbracelet/x/term`, already a dependency) and refuses an empty value
  there with `errEmptySecret`. Piped stdin is unchanged.
- **#419**: Windows named-pipe transport; its own chained plan when reached.

## Tasks

- [ ] **T1** (PR) `relay.log {cwd?}` + `docs/core-protocol.md` row
- [ ] **T2** (PR, closes #474) `AVAL_TERMINAL`, `ui.show` `terminal`, events and `ui.ls` + docs
- [ ] **T3** (PR, closes #475) tty read without echo, empty refused
- [ ] **T4** (#419) Windows named pipe: plan the chain, then build it

## Blocked on the owner (not run)

- #471: needs an authenticated ACP agent (`gemini` login) or `opencode` / a Claude Code ACP adapter installed.
- #393, #395: live sessions, real data, a pilot of about 40M tokens.
- #217: blocked by aval-desktop#7 parity; #169: blocked by #15 and #18.

## Out of scope

Relay writes over the protocol, the relay history UI, docking in desktop,
dropping desktop's `stty -echo` wrapper.
