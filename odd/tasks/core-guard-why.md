# guard.why and the last Dokploy push (#497)

aval-desktop #47 needs to know, from the core, whether a command would be
allowed, asked about or denied, and when the repository last pushed its
secrets to Dokploy.

One PR: `feat/core-guard-why`. Worktree `.claude/worktrees/guard-why`.

## Design

- `guard.why {cwd?, command}` calls a new `api.Hub.GuardWhy` seam. `cmd/aval`
  wires it to `guard.Explain` with the `RunOptions` that `aval guard why`
  builds. The result is `{decision, rule, level, layer, allowed}`:
  - `decision` is `deny` or `ask` when `Explain` reports that level and
    `allowed` is false, and `allow` otherwise.
  - With no matching rule the result is `{"decision":"allow"}`.
- `secrets.DokployTarget` gains `Pushed *time.Time`. `secretsPush` stamps it
  in UTC just before `SaveDokployTarget`, which runs only after
  `PushDokploy` succeeds. `secrets.ls` already returns the target, so
  `dokploy.pushed` needs no API change.

## Tasks

- [ ] **T1** `guard.why`: the Hub seam, the handler, the wiring and the protocol row
- [ ] **T2** `pushed` on `DokployTarget`, stamped by `secrets push`, plus the `secrets.ls` row

## Out of scope

A push history. Changing what `aval guard why` prints.
