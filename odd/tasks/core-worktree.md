# core-worktree: per-task worktrees and sub-agents with a parent

Issue: #14 (v0.4.0 · 04). Closes #14. Milestone v0.4.0 · aval core. Builds on
#13 (core socket API, `aval ctl`); #46 (`aval run --task`) builds on this.

Why: delegating work in parallel needs a worktree per task (its own branch,
ignored `.env` files, a port nobody else uses) and a tree of agents, so the core
can wait on, cancel or group the work. Today `wt` is zsh only and every terminal
sits flat in the `bg` workspace.

## Behaviour

- **Package** `internal/core/worktree`: a `core/*` leaf that imports nothing
  internal and runs `git`. It ports `wt`: `New` creates or reuses
  `<repo>/.worktrees/<name>` on branch `<name>` (from `base`, default HEAD),
  copies the repo's ignored `.env*` files except `.env.example`, and writes
  `PORT=` to `.env.local`. `List`, `Remove`.
- **Port.** Same start as `wt`: 3100 + cksum(name) % 500. Because two names can
  collide, a start already used by another worktree of the repo moves to the
  next free one; the choice is stored in the worktree's `.env.local`, which is
  what makes it stable across restarts. An existing `PORT=` is never rewritten.
- **Remove** refuses a dirty tree (`ErrDirty`); it deletes the branch only when
  `git branch -d` accepts it (merged), and says when the branch is kept.
- **Model.** `Terminal.ParentID` (persisted in the journal and snapshot, empty
  for a root). A task is the workspace `task-<name>`; its agents are the
  terminals in it. No separate task entity: path, branch and port are read back
  from the worktree on disk.
- **API, version 1, additive.** `run` accepts `parent` and `workspace`
  (the workspace is created when it is missing, like `bg`; an unknown parent is
  refused, and so is one that has exited);
  `ls` returns `parent` and `workspace`; `kill` takes `children`: with live
  children and no `children`, it refuses with `has_children` and the ids, and
  with `children` it stops them first. New methods `task.new`, `task.ls`,
  `task.rm`. New errors `dirty`, `has_children`.
- **CLI.** `aval ctl task new <name> [--base b] | ls | rm <name>`;
  `ctl run --parent id --workspace id`; `ctl kill --children id`.
- **zsh.** `wt <name> [base]`, `wt ls`, `wt rm` keep their interface and call
  `aval ctl task ...`; `cd` stays in zsh. `ctl task` runs on git alone, so `wt`
  needs no core running; the core serves the same three as `task.*` for other
  clients. `wt ls` now lists tasks (name, port, path), not the main checkout.
- **Budgets.** `task.new` under 1 s on a medium repo, `task.ls` under 50 ms
  (benchmarks; `git worktree add` dominates the first).

## Tasks

- [x] **T1 worktree**: `New`, `List`, `Remove`, port choice; tests on temp git repos (RED: `New` returns the dir, branch and a port).
- [x] **T2 model and run/ls/kill**: `ParentID`, `run` parent and workspace, `kill --children`.
- [x] **T3 task methods and ctl**: `task.new/ls/rm`, `aval ctl task`, flags.
- [x] **T4 wt in zsh**, protocol docs and changelog.

PRs, chained, each at most 400 changed lines: plan and deck · T1 · T2 · T3 · T4.

## Decisions taken

- Tasks live on disk, not in the model: the worktree is the truth, a second
  copy would drift.
- Port probing over a hash alone: distinct ports are an acceptance criterion.
- Refuse-then-confirm for parents (`has_children` + `children`), not an
  interactive prompt: the core has no terminal to ask on.
- No port bind check: another process can take the port later whatever we do.

## Out of scope

- Merging or PRs (ship), per-task containers, how zsh finds repos.
- `resize` and `Session.Resize` (the #13 handoff): the issue's criteria do not
  need them; left for its own PR.
- Refusing `task rm` while the task has live agents.
