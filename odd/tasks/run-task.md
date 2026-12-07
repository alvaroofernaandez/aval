# run-task: `aval run --task`

Issue: #46 (v0.4.0 · 05). Closes #46. Milestone v0.4.0 · aval core. Builds on
#14 (worktrees, `aval ctl`) and #13 (core socket API and events).

Why: launching a task from `odd/tasks/*.md` in parallel is branch, worktree,
terminal, agent and pasted text by hand, then a check of every terminal to see
who finished. One command should do it and say when it is done or stuck.

## Behaviour

- **Package** `internal/core/run`: a `core/*` package. It imports only
  `core/worktree`; the core socket, the notification and the filesystem are
  ports (`Agents`, `Notifier`, `Worktrees`) so tests run on fakes.
- **Parser.** `odd/tasks/<f>.md#T4` or the whole file (first unchecked item).
  An item is `- [ ] Tn text` (also `- [x]`, and bold ids as `**T1 name**:`) with
  its indented continuation lines joined by one space. An unknown id or a file
  with no open item is refused (`ErrNoItem`, `ErrNoOpenItem`).
- **Start.** Claims the run (the lock), makes the worktree `<file>-<tn>` (task
  from #14), composes the prompt (statement, "follow AGENTS.md", completion
  criterion: do not tick the checkbox, do not commit), starts the agent in the
  worktree through the core's `run` in workspace `task-<name>`, records it.
- **State.** `preparing`, `running`, `waiting`, `blocked`, `done`, `stopped`,
  persisted in `<state>/aval/runs/<id>.json`, one file per task item, written
  atomically. Agent states map: `working` and `clear` run, `idle` and the
  agent's own `blocked` (it asks for permission or input) wait, `error` blocks,
  `done` is done. A terminal exit of 0 is done, any other code is blocked. A
  `done` or `stopped` run ignores every later event.
- **Notify.** Entering `done` or `blocked` notifies once, through the relay's
  notification adapter.
- **Lock.** The claim creates `<id>.json` exclusively; an active run of the same
  item refuses a second start (`ErrRunning`); a `done` or `stopped` record is
  replaced.
- **Manage.** `aval run --list`, `--stop <id>`, `--clean`: clean removes the
  worktree and the record of `done` and `stopped` runs only when the tree is
  clean (#14's `Remove`), and keeps the rest.
- **Never** ticks a checkbox, commits, merges or opens a PR. On `done` the CLI
  shows the diff stat and leaves the worktree for review.
- **Budget.** Start under 2 s with a fake core (benchmark); idle tracking blocks
  on the socket, no polling.
- **Agent.** `--agent <command>` (default `claude`); the prompt is its last
  argument.

## Tasks

- [x] T1 parser and run record store (RED: `go-native.md#T4` yields its full text).
- [x] T2 orchestrator: start, transitions, one notification, lock, stop, clean.
- [x] T3 `aval run` CLI, core and notifier adapters, docs and changelog.

PRs, chained, each at most 400 changed lines: plan, deck and parser · store · start · track, stop, clean · CLI.

## Decisions taken

- Tracking runs in the foreground of `aval run` (it holds the socket
  subscription); `--list` reads the persisted records. A restarted `aval` sees
  the same runs; resuming the watch of an old run is not built.
- The worktree comes from `core/worktree` directly (git alone, as `ctl task`),
  the agent through the core socket: the same split `ctl` has.
- `idle` means waiting and the agent's `blocked` means waiting for an answer,
  per the issue's states; only `error` or a failed exit is `blocked` here.

## Out of scope

- Choosing tasks or planning their dependencies, merging, PRs, mobile
  notifications, resuming the watch of a run after a restart.
