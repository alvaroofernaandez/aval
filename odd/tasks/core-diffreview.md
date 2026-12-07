# core-diffreview: the diff review behind `aval core`

Issue: #216 (v0.5.0 · 07). Closes #216. Pairs with aval-desktop#6 (the review
view). Builds on #13 (core socket API).

Why: the desktop review view holds no diff parsing of its own. Core reads the
uncommitted diff, stores line comments and sends them to an agent, replacing the
herdr-app `diff-review` mod (left unchanged until Herdr is retired).

## Behaviour

- **Package** `internal/diffreview`, a new leaf (imports nothing internal). It
  ports `config/herdr-app/mods/diff-review/logic.js`: `Parse` (old and new line
  numbers, status, binary, renames, tab expansion), `AddedFileRows`,
  `CommentKey`, `FormatMessage`, `PickTargets`, `SendBlocker`, `StoreKey`.
  View-only helpers (`buildDisplay`, `moveCursor`, `SIZES`) stay in the view.
- **Reading.** `Read(cwd)` lists staged, unstaged and untracked files against
  `HEAD` (the empty tree before the first commit), read-only
  (`GIT_OPTIONAL_LOCKS=0`).
- **Store.** Comments persist as JSON under `<state>/review/`, one file per
  machine, repository and branch, written atomically; they survive a restart.
- **Protocol**, additive in version 1: `review.diff`, `review.ls`, `review.add`,
  `review.edit`, `review.rm`, `review.send`; errors `agent_busy` (target is
  `working` or `blocked`) and `ambiguous` (several agents, none named).
- **Send** targets the agents of the tab, else of the workspace; one message is
  written to the terminal and the comments are cleared after success.
- **Agent state.** Core keeps the last `agent.state` string per live terminal
  (today it only publishes it); send reads that, nothing else.
- **Layering.** `internal/core/api` may import `internal/diffreview` (ADR 0002
  amendment, then `archRules`, then the model).

## Tests

- RED first: the table ported from `logic.test.js` (assertions fail on a stub).
- A temporary repository for the file list; `t.TempDir()` for the store.
- Benchmark: a 2,000-line diff parses in under 100 ms.
- `node --test config/herdr-app/mods/diff-review` stays green.

## Out of scope

The desktop view, remote pull request review, semantic highlighting.
