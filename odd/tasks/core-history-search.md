# history.search, a hub read over past sessions (#499)

aval-desktop #41 needs to list and search past agent sessions from the core.
`aval history` needs a query word and is outside the protocol.

One PR: `feat/core-history-search`. Worktree `.claude/worktrees/history-search`.

## Measured on a real machine (2027-01-01)

- The index holds 1648 entries: 606 sessions and 1042 subagent transcripts
  (`<session>/subagents/agent-*.jsonl`). `claude --resume agent-...` is refused
  ("not a UUID and does not match any session title"), so `aval history`
  already prints resume commands that cannot work, and an empty query would
  bury the sessions.
- Building the index from nothing takes 41 s over 8.8 GB; from a current index
  it takes 0.09 s.

## Design

- `history.Build` skips `subagents` directories. This fixes `aval history` too.
  An old cache drops its subagent entries on the next build, so `Version` stays.
- `history.Query` gains `Before`. `history.Search` lists every session, newest
  first, when `Text` is blank. A text with no usable word still finds nothing.
- `history.search {query?, cwd?, limit?, before?}` -> `{"rows", "more"}` calls a
  new `api.Hub.History` seam. The handler checks the params: `limit` 0 means 50
  and the cap is 200. `cmd/aval` asks `Search` for one row more than `limit`,
  which is how it knows `more`.
- `here` is true when the row's `cwd` is the root of the repository holding
  `cwd`, or below it.
- The core keeps the index in memory between calls, guarded by a mutex. It
  starts from the cache of `aval history` and never saves it, because hub reads
  write no file.

## Tasks

- [x] **T1** `internal/agent/history`: skip subagents, `Before`, the blank-query listing
- [x] **T2** `history.search`: the Hub seam, the handler, the wiring and the protocol row

## Out of scope

`title`, `answer` and `turns`, agents other than Claude Code, `resumable`
(#471), deleting, and a faster first build.
