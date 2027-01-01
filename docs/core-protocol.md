# aval core protocol

The wire protocol of `aval core`, for clients written outside this repository (the
desktop app in Rust among them). The Go types are in `internal/core/api`; this page is
the short reference. Protocol version: **1**.

An agent conversation over ACP (`aval acp`) is not on this socket; its profile is
[acp-conversation.md](acp-conversation.md).

## Transport

The transport is a unix socket, or a named pipe on Windows, never stdio; see the [2026-12-10](adr/0008-process-boundary-core-memory-desktop.md#2026-12-10) and [2026-12-18](adr/0008-process-boundary-core-memory-desktop.md#2026-12-18) amendments to ADR 0008.

- A unix socket, mode `0600`: `$XDG_RUNTIME_DIR/aval/core.sock` when that variable is an
  absolute path, else `core.sock` in the state dir (`$XDG_STATE_HOME/aval/core/`, by
  default `~/.local/state/aval/core/`).
- On Windows, a named pipe in byte mode: `\\.\pipe\aval-core-<user SID>`, one per
  user; `--socket` takes a pipe path there.
- Only the user who runs the core may connect. On unix the server reads the peer's uid
  (`SO_PEERCRED` on Linux, `LOCAL_PEERCRED` on macOS) and answers anyone else with the
  `peer` error, then closes. On Windows the pipe's DACL (`D:P(A;;GA;;;<SID>)`) admits the
  current user only and remote clients are rejected, so `peer` is never sent there; a
  client refuses a pipe whose server process runs as another user, because the
  predictable name could be created first by someone else.
- One instance per state dir: the core holds an exclusive lock on `core.lock` there
  (`flock` on unix, `LockFileEx` on Windows).
- UTF-8 JSON, one object per line, `\n` terminated, at most 1 MiB per line.

## Messages

| Kind | Shape | Notes |
| --- | --- | --- |
| request | `{"id": 1, "method": "ls", "params": {...}}` | `id` is the client's, a positive integer |
| response | `{"id": 1, "result": ...}` or `{"id": 1, "error": {"code": "...", "message": "..."}}` | same `id` as the request; `id` 0 is an error sent before any request was read |
| event | `{"event": "terminal.output", ...}` | no `id`; only after `subscribe` |

Requests on one connection are answered in order.

## Handshake

The first request must be `hello` with `{"version": 1}`; the answer repeats the server's
version. Any other first request gets `handshake`, a different version gets `version`,
and the connection closes after either.

The result carries more than the version. Each field is additive: the protocol version
stays 1 and a client ignores the fields it does not know.

| Field | Meaning |
| --- | --- |
| `build` | the core's build version (`0.6.0`), `dev` for a source build |
| `methods` | every method the core serves, sorted, `hello` included |
| `events` | every event the core pushes, as in [Events](#events) |
| `started` | when the core started, RFC 3339 in UTC; the same on every connection, so a client computes the uptime |

A client finds out whether the core is new enough without calling a method and reading
`bad_request: unknown method`: the minimum core is the one whose `methods` contains what
the client calls (and whose `events` contains what it waits for). Otherwise it tells the
person to update aval. A request with other fields than `version` still works, and an old
client that sends `{"version": 1}` and reads only `version` is unaffected.

## Methods

| Method | Params | Result |
| --- | --- | --- |
| `hello` | `{"version": 1}` | `{"version": 1, "build": "0.6.0", "started": "2026-12-18T08:00:00Z", "methods": ["agents", "hello", ...], "events": ["agent.state", ...]}`, see [Handshake](#handshake) |
| `ls` | none | `[{"id", "command", "cwd", "state", "exit_code", "parent", "workspace"}]` |
| `run` | `{"command": ["sh", "-c", "..."], "cwd": "/abs/dir", "parent": "t1", "workspace": "task-a", "restart": true}` | `{"id": "t1"}`; the program runs with core's environment plus `AVAL_TERMINAL=t1`, its own id |
| `send` | `{"id": "t1", "data": "<base64>"}` | `{}`, bytes typed as they are |
| `resize` | `{"id": "t1", "cols": 120, "rows": 40}` | `{}` |
| `wait` | `{"id": "t1", "timeout_ms": 5000}` | the `ls` entry plus `"tail": "<base64>"` |
| `kill` | `{"id": "t1", "children": true}` | `{}`; an exited terminal is not an error |
| `task.new` | `{"cwd": "/abs/repo", "name": "login-fix", "base": "main"}` | `{"name", "path", "branch", "port", "workspace"}` |
| `task.ls` | `{"cwd": "/abs/repo"}` | `[{"name", "path", "branch", "port", "workspace"}]` |
| `task.rm` | `{"cwd": "/abs/repo", "name": "login-fix"}` | `{"branch_kept": false}` |
| `review.diff` | `{"cwd": "/abs/repo", "path": "src/a.go"}`, `path` optional | `{"root", "branch", "files": [{"path", "old_path", "status", "binary", "untracked", "add", "del", "rows"}]}` |
| `review.ls` | `{"cwd": "/abs/repo", "machine": ""}` | `[{"id", "key", "path", "side", "line", "code", "text"}]` |
| `review.add` | `{"cwd", "machine", "path", "side": "new", "line": 3, "code": "...", "text": "..."}` | the comment |
| `review.edit` | `{"cwd", "machine", "id", "text"}` | the comment |
| `review.rm` | `{"cwd", "machine", "id"}` | `{}` |
| `review.send` | `{"cwd", "machine", "workspace": "bg", "tab": "t1.tab", "terminal": "t1"}` | `{"terminal": "t1", "sent": 2}` |
| `review.watch` | `{"cwd": "/abs/repo"}` | `{}`; only on a subscribed connection; then `diff.changed` events, see [Diff watch](#diff-watch) |
| `review.unwatch` | `{"cwd": "/abs/repo"}` | `{}`; ends this connection's watch of that repository |
| `subscribe` | `{"terminals": ["t1"], "replay": true}`, empty for every terminal, `replay` optional | `{}`, then events |
| `ui.show` | `{"id": "u1", "kind": "form", "payload": {...}, "terminal": "t3"}`, `id` empty for a new panel; `terminal` optional, the caller's `$AVAL_TERMINAL` (genui sends it) | `{"id": "u1", "rev": 1}`; the panel keeps `terminal` only when it names a live terminal |
| `ui.ls` | none | `[{"id", "kind", "rev", "payload", "answered", "terminal"}]`, in creation order; `terminal` is the terminal live when the panel was shown (it stays after that terminal exits), absent when not known; `ui.shown` is not replayed, so a late client calls it after `subscribe`; panels are lost when core restarts |
| `ui.answer` | `{"id": "u1", "rev": 1, "answer": {...}}` | `{}` |
| `ui.wait` | `{"id": "u1", "rev": 1, "timeout_ms": 5000}` | `{"answer": {...}}` |
| `agents` | none | `[{"terminal", "state", "since", "spend_usd", "kind", "msg", "tool"}]`, most urgent first; `kind`, `msg` and `tool` as in `agent.state`, absent unless the state came with them |
| `usage` | none | `[{"provider", "spend_usd", "tokens", "window": "7d", "share_percent", "limit_source"}]`; `spend_usd` and `share_percent` are `null` (n/a) when not known, see [usage limits](usage-limits.md) |
| `usage.window` | none | `[{"provider", "active", "start"?, "end"?, "remaining_s"?, "spend_usd", "tokens", "share_percent", "limit_source"}]`: each provider's open 5-hour block, built from that provider's own transcripts with the block rules of `aval usage`; `start` and `end` (RFC 3339) and `remaining_s` exist only while `active`; `spend_usd` and `share_percent` are `null` (n/a) when not known; `share_percent` is the status line's 5-hour share (Claude Code only, equal to `block_5h.share_percent` of `aval usage --json`) and `limit_source` is `status_line` or `none` (`session_file` is reserved for a provider that exposes one); see [usage limits](usage-limits.md) |
| `usage.week` | none | `{"billing", "days": [{"date", "tokens", "spend_usd"}], "agents": [{"agent", "model", "tokens", "spend_usd"}], "limits": [{"provider", "percent", "source", "available"}]}`: the last 7 calendar days, today included, in the core's time zone; `days` has 7 entries, oldest first (`[]` when the core was started without a usage source), each equal to that date's row of `aval usage --by day`; `agents` groups the same days by agent (`claude`, `pi`) and model, most tokens first; `spend_usd` is `null` (n/a) unless `billing` is `api` and something is priced; `limits` has one entry per provider in use with its weekly share, `source` `status_line` (Claude Code), `session_file` (Codex) or `none`, and `available` false with `percent` `null` when nothing is exposed; a limit is never estimated |
| `focus` | `{"focused": true}` | `{}` |
| `decks.ls` | `{"cwd": "/abs/repo"}` | `[{"name", "spec", "pdf", "stale", "built"}]`, sorted by name; the `*.deck.json` of `<repo>/docs/decks/` and `~/Documents/aval/decks/<project>/`; `pdf` is `null` until built and `built` (the PDF's modification time, RFC 3339) is then absent; `stale` is true when the spec is newer than its PDF; `[]` without decks; `bad_request` outside a repository |
| `decks.get` | `{"cwd": "/abs/repo", "name": "a"}` | `{"name", "spec", "pdf", "stale", "built", "slides": [{"layout", "eyebrow", "title", "lede", "items": [{"title", "text", "tag", "tone"}]}]}`: the `decks.ls` entry of `<name>.deck.json` (first deck dir that holds it) with its slides, read and validated as `aval deck build` reads them; speaker notes, tables and chips are left out and empty fields are absent; an unknown name is `not_found`; a name that is empty or a path, or a spec that fails validation, is `bad_request` |
| `decks.check` | `{"cwd": "/abs/repo", "name": "a"}` | `{"problems": [{"slide", "text"}]}`: every problem of `<name>.deck.json` (found as `decks.get` finds it), read and validated as `aval deck check --json` prints them; `slide` is 1-based, 0 for the deck as a whole (a spec that does not parse is one such problem); `[]` for a valid spec; the layout check of a build is not run; an unknown name is `not_found`, a name that is empty or a path is `bad_request` |
| `decks.build` | `{"cwd": "/abs/repo", "name": "a"}` | `{"pdf": "/abs/<dir>/a.pdf"}`: builds `<name>.deck.json` (found as `decks.get` finds it) as `aval deck build` does, writing the PDF beside the spec, the path `decks.ls` reports; the call holds its connection until the build ends, so a client builds on a connection of its own; a `decks.build` of a deck already building is `bad_request`; each step sends [`deck.progress`](#events); a spec that fails validation or the layout check writes nothing and is `bad_request` with `data: {"problems": [{"slide", "text"}]}`, as `decks.check` gives them (an overflow is one problem per slide); no browser, or a browser that fails, is `internal`; an unknown name is `not_found`, a name that is empty or a path is `bad_request` |
| `memory.search` | `{"query": "socket", "project": "aval", "type": "decision", "limit": 20}`, `project`, `type` and `limit` optional | `[{"id", "project", "type", "scope", "title", "content", "topic_key", "created_at"}]`, newest first, from the store `aval memory search` uses; `topic_key` is absent unless set and `created_at` (RFC 3339) unless the store predates it; `limit` is 20 by default and at most 100; hits that would take the line past 1 MiB are left out, oldest first; a blank `query` or a negative `limit` is `bad_request`, a store failure `internal` |
| `memory.status` | none | `{"backend": true, "store": "sqlite"}`: `backend` is false when the core has no memory store wired, so a client can tell it from a `memory.search` with no hits; `store` is the store `aval memory` uses (`sqlite` or `engram`, from `AVAL_MEMORY_STORE`, `sqlite` when unset), absent when `backend` is false; another `AVAL_MEMORY_STORE` value wires no store, so `backend` is false |
| `runs.ls` | none | `[{"id", "file", "item", "title", "commit", "path", "branch", "terminal", "state", "started", "tests"}]`, oldest first, the run store `aval run --list` shows; `title` is the plan item's text (absent in runs started before aval recorded it); `commit` is the newest commit that only the run's branch holds, absent while the agent has committed nothing, and looked up once after the run ends; `tests` is `{"passed", "total"}` in Go packages from the last `go test` the agent ran (an `ok` line passes, a `FAIL` line fails), read from its Claude Code transcript on each agent event; a command that pipes its output is skipped, and the field is absent until a run is seen and for other agents; `state` is `preparing`, `running`, `waiting`, `blocked`, `done` or `stopped`; changes arrive as [`run.changed`](#run-changes) |
| `plan.ls` | `{"cwd": "/abs/repo"}` | `[{"file": "odd/tasks/x.md", "items": [{"id": "T1", "done": true, "text"}], "deck": {"state", "slides"}}]`, one entry per `odd/tasks/*.md` of the repository holding `cwd`, items read as `aval run --task` reads them; `deck` is `{"state": "none"}` without `<slug>.deck.json` in the deck dirs, else `{"state": "ok"|"stale", "slides": 7}`, `stale` when the plan was modified after the spec; `bad_request` outside a repository |
| `guard.levels` | `{"cwd": "/abs/dir"}`, `cwd` optional | `{"rules": [{"rule", "level", "layer"}], "preset", "protected": [{"glob", "layer"}], "allowed": ["cmd", ...], "last": {"time", "command", "rule", "exact", "agent", "cwd"}}`: every guard rule's `level` (`deny`, `ask` or `allow`) and the `layer` that set it (`built-in`, `global` or `project`), read as the hook reads it from `cwd`; without `cwd` the global layers only; a project policy only tightens; `preset` is the preset (`strict`, `balanced`, `relaxed`) whose levels the global policy sets for every rule, absent when none matches; `protected` is each `protect` glob of the global and project policy with its layer, `~/` and a project-relative glob already expanded to an absolute path; `allowed` is the allow-list; both are absent when empty or unreadable; `last` is the last denied command, `time` (RFC 3339, fractional seconds allowed) when it was recorded, `exact` false when the command was redacted or cut, `agent` the runtime whose hook denied it (`claude` or `opencode`) and `cwd` its absolute directory, each absent when unknown; `last` is absent when there is none; a relative `cwd` is `bad_request` |
| `guard.why` | `{"cwd": "/abs/dir", "command": "rm -rf /"}`, `cwd` optional | `{"decision", "rule", "level", "layer", "allowed"}`: how the guard hook decides `command` from `cwd`, as `aval guard why` explains it; `decision` is the hook's verdict, `allow`, `ask` or `deny`; `rule` is the rule that matched, `level` its level and `layer` the layer that set it (as in `guard.levels`); `allowed` is true when the allow-list let the command pass, and `decision` is then `allow`; with no matching rule the answer is `{"decision": "allow"}` alone; without `cwd` the global layers only; it runs nothing; an empty `command` or a relative `cwd` is `bad_request` |
| `secrets.ls` | `{"cwd": "/abs/dir"}`, `cwd` optional | `{"names": ["A_KEY", ...], "entries": [{"name", "var", "env", "state", "reason", "last_used", "refs", "refs_more"}], "dokploy": {"url", "app", "pushed"}}`: the stored secret names, sorted; never a value; with `cwd`, `entries` is each entry of the `.aval/secrets.manifest` of the repository holding `cwd`, in file order; `state` is `pending` (requested, no value yet), `stored` or `missing`; a stored name no entry names gets no entry, because the keychain is shared by every project; `env` (`dev` or `prod`) is absent for an entry of every environment and `reason` is present only for `pending`; with `cwd`, `dokploy` is where `aval secrets push dokploy` last pushed the repository, recorded in the private folder (`dokploy.targets`, keyed by repository root), never in the repository: `url` is scheme, host and path only (no userinfo, query or fragment) and `app` the app id, never a token; `pushed` (RFC 3339, UTC) is when that push succeeded, absent for a target recorded before aval kept it; a failed push changes nothing; `dokploy` is absent when not recorded; `last_used` (RFC 3339, UTC) is the newest `aval secrets exec` that injected the name, from `secrets.log`, absent when never logged; `refs` is `[{"path", "line"}]`, every line of the repository that reads the entry's variable (`path` relative to the repository root, `line` 1-based, at most 20, paths sorted), absent when none, and `refs_more` counts the ones left out (absent when 0); with `cwd` the call walks the repository source and reads the whole `secrets.log`, so a client calls it when a view opens, never on a timer; a `cwd` outside any repository reads `<cwd>/.aval/secrets.manifest`; without `cwd`, or with a missing or unreadable manifest, there are no `entries`; a keychain that cannot list is `internal`; a relative `cwd` is `bad_request` |
| `relay.status` | `{"cwd": "/abs/dir"}`, `cwd` optional | the object `aval relay status --json` prints from `cwd`: `{"enabled", "window", "runtime", "tier", "source", "err_pct", "repo", "paused", "note", "state_dir", "relays", "last"}`; `note` is `"on"` or `"off"`, the handoff note the next boundary uses; `repo` is the repository holding `cwd` (or `cwd` outside one); without `cwd`, `repo` and `paused` are absent; a relative `cwd` is `bad_request` |
| `relay.note.set` | `{"on": true}`, `on` required | `{"note": "on"\|"off"}`: writes `relay.note` in the user config, as `aval config set` does, and the relay state the boundary hook reads, so the next boundary follows it with no `aval relay enable`; `aval relay note on\|off` runs the same code; a missing `on` is `bad_request`, an unwritable config is `internal` naming the path |
| `relay.log` | `{"cwd": "/abs/dir"}`, `cwd` optional | the rows `aval relay log --json` prints, oldest first (`at`, `session_id`, `trigger`, `action`, `source`, `tokens_before`, `tokens_after`, `floor`, `repo`, and the measured `relay_ms`, `freed_pct`, `quality` when known); with `cwd`, only the relays whose `repo` is the repository holding `cwd`; `[]` when none; a relative `cwd` is `bad_request` |
| `doctor.run` | none | `[{"id", "status", "message", "fixable"}]`, the checks `aval doctor --json` runs, without `--fix` or `--security`; it checks the aval install (the repository `$AVAL_REPO` or the install record names), never the client's project; no aval repository found is `internal` |
| `notes.ls` | `{"cwd": "/abs/dir"}` | `[{"date", "kind", "text", "evidence"}]`, oldest first as in the file: the notes `aval notes` prints from `<repo>/.aval/notes.md` of the repository holding `cwd`; `date` is `YYYY-MM-DD`, `kind` is `next`, `gotcha` or `decision`, `evidence` is absent when the note has none; no notes file is `[]`; no `cwd`, a relative one or one in no repository is `bad_request` |
| `lessons.ls` | none | `[{"name", "paths", "commands", "body"}]`, sorted by name: the lessons `aval lesson list` loads (`$AVAL_LESSONS_DIR`, else `~/.claude/lessons`), with the path globs and command patterns as written and the body the hook injects |
| `backups.ls` | none | `[{"id", "time", "entries", "pinned", "failed", "pending", "legacy", "reason", "origin", "size", "paths"}]`, newest first: the runs of `~/.aval-backup` that `aval restore --list` shows; `time` is RFC 3339; `reason` (why a run failed) and `origin` (the command that made it) are absent when empty; `size` is the bytes of the run's saved copies and `paths` the paths it touched, in manifest order; both are absent for a run without a readable manifest (`legacy`), `size` also when nothing was saved; a store that cannot be read is `internal` |
| `dev.ls` | none | `[{"name", "root", "ready"}]`, by name: the dev-mode sandboxes `aval dev ls` shows (`$XDG_CACHE_HOME/aval/dev`, else `~/.cache/aval/dev`); `ready` is false until the sandbox's first install finished; a base that cannot be read is `internal` |
| `update.check` | none | `{"current", "latest", "channel", "checked"}`: `current` is the core's build (`dev` for a source build); `latest` is the newer version the last update check saw, absent when there is none, when it is not newer than `current`, with `update_check = off` or with `AVAL_NO_UPDATE_CHECK`; `channel` is the build's release channel (`stable`, `prerelease` or `dev`), the one the update notice follows; `checked` is the RFC 3339 time of the last check attempt, absent before the first; read from the cache only, never the network; while core serves it refreshes that cache in the background, at most once a day and never on a dev build, with `update_check = off` or with `AVAL_NO_UPDATE_CHECK` |
| `hooks.ls` | `{"cwd": "/abs/dir"}`, `cwd` optional | `[{"event", "matcher", "type", "command", "source"}]`, one per hook handler: `type` is the handler's kind as written (`command`, `prompt`, ...) and `command` is `""` for one that runs no command; `source` is `user` (`~/.claude/settings.json`), then `project` (`<repo>/.claude/settings.json`) and `local` (`<repo>/.claude/settings.local.json`) of the repository holding `cwd`; events sorted by name, groups and handlers in file order; `matcher` is `""` for a group without one; without `cwd` the user hooks only; a missing or unreadable file adds nothing; a relative `cwd` is `bad_request` |
| `history.search` | `{"query": "changelog", "cwd": "/abs/dir", "limit": 50, "before": "2026-12-01T10:00:00Z"}`, all optional | `{"rows": [{"id", "agent", "cwd", "project", "excerpt", "last", "resume", "here"}], "more"}`: the past sessions `aval history` searches; with a `query` every word must match, best first, then newest; an empty `query` lists every session, newest first; `before` (RFC 3339) keeps the sessions last active earlier, so the `last` of the final row of a listing asks for the next page; `limit` is 50 by default and at most 200, and `more` is true when rows were left out; `agent` is `claude`, the only agent indexed; `excerpt` is the first prompt with credentials masked; `last` is RFC 3339 in UTC, fractional seconds allowed; `resume` is the shell line that resumes the session; `here` is true when the session ran inside the repository holding `cwd` and absent otherwise, and `cwd` never filters; subagent transcripts are left out; the first call reads every transcript the index of `aval history` does not hold, which can take tens of seconds; a relative `cwd`, a `limit` below 0 or above 200 or a `before` that is not RFC 3339 is `bad_request` |
| `notify.get` | none | `{"sound": {"enabled", "blocked", "done"}, "dnd": {"start", "end"} \| null, "path"}`: the notification settings in `notify.toml`, read again on each call and adopted, so a hand edit applies from then on (a missing file gives `enabled: false`, `Ping`, `Glass` and `dnd: null`; an invalid file is `bad_request` naming the key and an unreadable one `internal`, and core keeps the settings it had); `path` is the file `notify.set` writes; changes arrive as `notify.changed` |
| `notify.set` | `{"sound": {"enabled": true, "blocked": "Ping", "done": "Glass"}, "dnd": {"start": "22:00", "end": "08:00"}}`, `dnd` `null` for no quiet hours | the stored settings as `notify.get` returns them; a full replace, validated as the file is (a sound name is letters, digits, `.`, `_` and `-`, not first; times are `HH:MM`; both `dnd` keys or none), and a failure is `bad_request` whose message names the key (`sound.blocked`) with nothing written; an invalid `notify.toml` is refused the same way and never overwritten; the file is replaced atomically (a new one is mode `0600`) and its comments are not kept; the next `blocked` or `done` uses the new settings, with no restart |
| `model` | none | `{"seq": 41, "workspaces": [{"id", "name", "tabs": [{"id", "name", "layout", "panes"}]}]}`, see [the model](#the-model) |
| `workspace.new` | `{"id": "w2", "name": "api"}`, `id` optional | `{"id": "w2"}` |
| `workspace.rename` | `{"id": "w2", "name": "backend"}` | `{}` |
| `tab.new` | `{"workspace": "w2", "name": "dev", "cwd": "/abs/dir", "command": ["zsh"], "restart": true, "cols": 80, "rows": 24}`, `name`, `command`, `restart`, `cols`, `rows` optional | `{"tab": "t3.tab", "pane": "t3.pane", "terminal": "t3"}` |
| `tab.rename` | `{"id": "t3.tab", "name": "build"}` | `{}` |
| `pane.split` | `{"pane": "t1.pane", "dir": "row", "cwd": "/abs/dir", "command": ["zsh"], "restart": true, "cols": 80, "rows": 24}`, all but `pane` and `dir` optional | `{"pane": "t2.pane", "terminal": "t2"}` |
| `pane.close` | `{"pane": "t1.pane", "children": true}` | `{}` |
| `pane.move` | `{"pane": "t3.pane", "target": "t1.pane", "dir": "column"}` | `{}` |
| `pane.resize` | `{"pane": "t1.pane", "dir": "row", "delta": 100}` | `{}` |

`resize` sets the size of a running terminal in cells; the program gets `SIGWINCH`
as with any terminal. `cols` and `rows` are 1 to 65535; one that is missing or out of
range is `bad_request`, an unknown terminal `not_found` and one that has exited
`not_running`. `run` takes the same `cols` and `rows`, both or neither (one alone is
`bad_request`), so the first output is already at that size; without them the PTY
keeps the size of the system. Both were added within version 1: a client that never
sends them is unaffected. Core does not keep the size (`ls` does not show it), so a
client sends it again after it reconnects to a core that restarted.

`parent` and `workspace` of `run` are optional (added in version 1, older clients
are unaffected). `parent` is a terminal that is still running; the new terminal
records it (`ls` shows it, empty for a root) and the record survives a restart.
`workspace` is where the terminal's tab goes, `bg` when empty, and it is created
when it does not exist yet. A parent that is unknown is `not_found`, one that has
exited is `not_running`, and a workspace id the model already uses is `bad_request`.

`restart` of `run` is optional and false by default, so older clients are unaffected.
A terminal started with `"restart": true` runs its command again, in the same `cwd`
and with the same id, pane and `parent`, when core is stopped and started again (a
clean stop or a crash). Until its command has started it is `restoring`; then it is
`alive`. If the command does not start it is `exited` with `exit_code` 127 and core
serves as usual. Terminals restart in id order, so a parent starts before its
children. A terminal without `restart`, and any terminal a client stopped with
`kill`, comes back `exited` with its last output. The process itself is not
preserved: it is a new one. Core does not store a terminal's size, so it
starts at the core default (no `cols` and `rows`); a client sends `resize` again
once the terminal is `alive`.

**`restoring` to `alive` is a new stream.** The new process has an empty replay
buffer and its `seq` restarts at 0. A client that sees a terminal go from
`restoring` to `alive` in `model.changed` (or in `ls`) must discard what it holds for
that terminal (clear the pane) and read `terminal.output` from `seq` 0, with no
`terminal.resync`. The saved 16 KiB tail is replayed only to a client that attaches
while the state is still `restoring`.

`kill` of a terminal with live sub-agents (its children, grandchildren and so on) is
refused with `has_children` and the message ends with their ids after a colon, for
example `t1 has live children: t2 t3`; send it again with `"children": true` to stop
them first, deepest first. `ls` always shows the `workspace`.

A task is a git worktree of the repo holding `cwd` (the main checkout, also when `cwd`
is inside one of its worktrees): `task.new` creates or reuses `<repo>/.worktrees/<name>`
on branch `<name>` made from `base` (HEAD when empty), copies the repo's ignored `.env*`
files except `.env.example`, and writes a `PORT=` line to its `.env.local` unless it
already has one. The port is 3100 to 3599, no two tasks of a repo share one, and it
stays the same because it is stored in `.env.local`. `workspace` is `task-<name>`: pass
it to `run` to start an agent in the task. `task.rm` refuses a worktree where terminals
run (`has_children`, with their ids in the error's `data`, for example
`{"terminals": ["t1", "t2"]}`) and one with uncommitted changes (`dirty`), removes it
otherwise, and deletes the branch only when it is merged (`branch_kept` is
true when it was left). An unknown task is `not_found`;
a bad name, an unknown `base` or a `cwd` that is not a repo is `bad_request`.

`state` is `created`, `alive`, `restoring` or `exited`. `wait` without `timeout_ms`
waits until the terminal exits. Byte fields (`data`, `tail`) are base64, as Go encodes
`[]byte`. A subscribed connection should make no further requests, except `review.watch` and `review.unwatch`: their replies interleave with events.

`guard.levels`, `guard.why`, `secrets.ls`, `relay.status`, `relay.log`, `doctor.run`, `notes.ls`,
`lessons.ls`, `backups.ls`, `dev.ls`, `update.check`, `hooks.ls` and `history.search` are the hub's reads,
added within version 1; none writes a file. Writes stay CLI-only and are never
protocol methods: setting a guard level, reading or setting a secret value,
`aval doctor --fix`, adding a note or a lesson, restoring a backup, running an update check over the network or an update, and releases. A client runs the `aval` command in a terminal
it owns for those. The one exception is `notify.set` (amended 2026-12-18, #417), which
replaces `notify.toml` for a client's notification settings. A core started without these sources answers each one empty.

## Diff review

The review methods (`review.*`, added within version 1) read the uncommitted diff of
the repository holding `cwd`, keep line comments and send them to an agent. They
need git on the core's `PATH`.

`review.diff` lists the staged, unstaged and untracked files against `HEAD` (the empty
tree before the first commit), sorted by path, without rows. With `path` it returns
that one file with its `rows`: `kind` is `@` (hunk header), `+`, `-`, ` ` (context) or
`\` (no newline marker), and `old` and `new` are the line numbers on each side, absent
where a row has none. `status` is `M`, `A`, `D` or `R` (then `old_path` is the source).
Tabs are expanded to 4-column stops. An untracked file is one all-added hunk; one that
is larger than 1 MiB, not a plain file or holding a NUL byte is `binary` with no rows,
and at most 500 untracked files are listed. A `path` that is not in the list, `../x`
included, is `not_found`; a `cwd` that is not a repository is `bad_request`. Reading
writes nothing under `.git`.

Comments are stored in the state dir (`review/`, one file per machine, repository and
branch, mode `0600`), so they survive a restart and a comment of another branch,
repository or `machine` is never listed. `machine` is a name the client chooses for
where the repository lives (empty for the core's own machine). `side` is `old` for a
removed line and `new` for any other, `line` is its number on that side (1 or more),
and `code` the text of the line. A blank `text`, a missing `path` or another `side` is
`bad_request`; an unknown `id` is `not_found`.

`review.send` types every comment of the repository into one terminal as a single
bracketed paste followed by Enter, then deletes exactly those comments; any failure
keeps them. The message lists the comments by file and line with the code of each.
Control bytes other than newline and tab are dropped from it, so a comment cannot end
the paste. The target is `terminal` when named, else the only agent of `tab` in
`workspace`, else the only agent of `workspace`; an agent is a running terminal that
has reported an `agent.state`. No comments is `bad_request`, no agent `not_found`,
several agents with none named `ambiguous` (the message lists their ids), and an agent
whose state is `working` or `blocked` `agent_busy` (the message says which). A named
terminal that has exited is `not_running`. Sends are serialised, so no comment goes
out twice.

## Agents, spend and notifications

`agents` lists the terminals that reported a state, most urgent first: `blocked`,
`error`, `done`, `working`, then `idle`; in the same state the one that has waited
longest comes first, then by id. `since` is when the agent entered its state. A
terminal that exited is not listed. To stop an agent, `kill` it.

`spend_usd` is the estimated cost of the transcripts `aval usage` reads (#29): the
entries whose project is the terminal's `cwd`, from the time the terminal started.
Core reads them in the background and answers from the last read (at most 30 s old),
so the first events after `aval ctl serve` starts, and agents with no priced
transcript, carry no `spend_usd`. Measured on the development machine, one full read
of 123 transcript folders took 13.6 s; that is why a lookup never waits for it.

Core notifies on its own, with no client connected: when an agent changes to `blocked`
or `done`, it shows an OS notification and, if enabled, plays a sound. It stays quiet
while any connected client has reported `focus` with `focused: true`; a client that
hangs up stops holding the focus. It is quiet too inside the do-not-disturb hours. The
notifier is asynchronous and gives up on a notification after 200 ms, so it never
slows an event. Sounds, the sound names and the do-not-disturb hours come from
`~/.config/aval/notify.toml` (template: `config/aval/notify.toml`); sounds are off by
default and an invalid file stops `aval ctl serve` with an error naming the key.
`aval ctl serve` reads the file at start and again on each `notify.get` and `notify.set`;
a client changes it with `notify.set`, which applies at once, and a hand edit applies at
the next of those calls or the next start.
These methods and fields were added within version 1.

## Generative UI panels

An agent shows a panel (a review, checklist, kanban, form or table; core stores `kind`
and `payload` as they come and does not check them) and waits for the person's answer.
Panels live in core's memory, not in the persistent model. Showing a panel again with
its `id` replaces it and raises `rev` by one. `ui.answer` is for the desktop: it
returns `stale` when `rev` is not the current revision, `not_found` for an unknown
`id`, and `bad_request` for a second answer to the same revision. `ui.wait` returns the
answer to `rev`, at once when it already came; it returns `stale` when the panel is
shown again meanwhile (the agent should show it again), and `timeout` when
`timeout_ms` runs out. These methods were added within version 1.

Agents reach them through `aval ctl ui-mcp`, a stdio MCP server with one tool,
`aval_ui` (`kind`: `review`, `checklist`, `kanban`, `form` or `table`; `payload`; and
`id` to show a panel again). The generated configuration registers it as the MCP server
`aval-ui`: Pi gets it in `mcp.json`, and `aval sync` registers it with Claude Code at the
user scope through `claude mcp add-json` (`aval sync --dry-run` only prints the plan;
a server of that name that aval did not create is left alone). The tool
returns `{"id", "rev", "answer"}`; a `stale` failure tells the agent to show the panel again.

## The model

`model` returns every workspace, tab, layout tree and pane, so a client never
re-implements layout logic. `layout` is a leaf `{"pane": "t1.pane"}` or a split
`{"dir": "row|column", "ratio": 500, "a": {...}, "b": {...}}` (`ratio` in thousandths
for the first side). `panes` maps each pane id to its terminal: `{"id", "cwd",
"command", "size": {"cols", "rows"}, "state", "no_restart", "parent_id",
"exit_code"}`, all keys always present. It has no `tail`: up to 16 KiB per terminal
would pass the 1 MiB line limit with many terminals; get output from `subscribe`
with `replay`. `seq` is the seq of the last journaled model event and survives a
core restart. Added within version 1.

Every `model.changed` carries `change.seq`, the seq of that event. To follow the
model without a gap or a duplicate: subscribe, call `model`, then drop each
`model.changed` whose `change.seq` is not above the `seq` of the result. A client
that sees a `change.seq` more than one above the last it applied calls `model` again.

### Panes

`pane.split` splits `pane` along `dir` (`row`: side by side, `column`: stacked) and
puts a new terminal in the new pane, second, at ratio 500. `cwd` defaults to the
target terminal's, `command` to `[$SHELL]` as the core process reads it, else
`["/bin/sh"]`; `restart`, `cols` and `rows` are those of `run`. A command that does not
start is `spawn` and leaves the pane with an exited terminal (127).

`pane.close` kills the pane's terminal when it runs (a terminal killed this way is
not restarted), waits until its exit is recorded, then closes the pane; closing the last
pane of a tab closes the tab. The rule of `kill` holds: live sub-agents of the terminal
make it `has_children` until the call is repeated with `"children": true`, which stops
them too (their own panes stay, exited). A pane of an exited terminal just closes.

`pane.move` puts `pane` next to `target` along `dir`, in the same tab; `pane.resize`
grows `pane` by `delta` thousandths (negative shrinks it) along `dir`, keeping each
side at 50 or more of 1000. An unknown pane, or a `target` that is not in the tab of
`pane`, is `not_found`; a `dir` that is not `row` or `column`, or no split in that
direction holding the pane, is `bad_request`. A closing core answers `internal`. Every
change publishes `model.changed`. All were added within version 1.

### Workspaces and tabs

`workspace.new` makes an empty workspace. Without `id` it is `w<N>`, N the first free
number; an id already used by any workspace, tab, pane or terminal, or a blank `name`,
is `bad_request`. `workspace.rename` and `tab.rename` set a name: an unknown id is
`not_found` (a workspace id given to `tab.rename` too), a blank `name` `bad_request`.

`tab.new` makes a tab with one pane running a new terminal, in an existing workspace
(an unknown one is `not_found`; only `run` creates a workspace). `name` defaults to the
command, `command` to `[$SHELL]` as the core process reads it, else `["/bin/sh"]`;
`restart`, `cols` and `rows` are those of `run`, as in `pane.split`. A command that does
not start is `spawn`. No method closes a workspace or a tab: a tab goes with its last
pane, a workspace stays. All were added within version 1.

## Events

| Event | Fields | Meaning |
| --- | --- | --- |
| `terminal.output` | `terminal`, `data` (base64), `seq` | bytes the terminal printed; `seq` is the offset of the first byte, absent for 0 |
| `agent.state` | `terminal`, `state`, `from`, `at`, `spend_usd`, `kind`, `msg`, `tool` | the agent's state in that terminal, as the PTY layer parses it from the output (#11): `working`, `blocked`, `done`, `idle` (`error` and `clear` are passed on too). `from` is the state before (absent for the first one), `at` the time of the change (RFC 3339), `spend_usd` the agent's spend since its terminal started (absent when unknown). A `blocked` state may carry what the agent asks: `kind` (`permission`, `question` or `auth`), `msg` (up to 2048 bytes, invalid UTF-8 replaced) and `tool`, the word after `approve ` and before `:` in `msg` (`Bash`; absent when `msg` has another shape, such as `trust this folder`: only Claude Code's wording is observed). A state reported without a `msg` carries none of the three, so they are cleared by the next state. Answering the prompt is still `send` |
| `terminal.exit` | `terminal`, `exit_code` | the terminal's program ended (`exit_code` 0 is sent). Sent to the subscribers whose `terminals` filter matches, after the terminal's last `terminal.output` and after the `model.changed` `state` event that records the exit; never dropped. Prefer it to that `state` event, which names the pane (`t1.pane`), not the terminal, and carries the tail. Not sent when core closes and will run the terminal again |
| `diff.changed` | `root` | the uncommitted changes of the repository at `root` changed; sent only to the connections that called `review.watch` on it |
| `run.changed` | `run`, `removed` | a run of `aval run --task` was added, changed state or was removed (`aval run --clean`); `run` is the `runs.ls` entry (as it was, when `removed` is true); sent to every subscriber, never dropped, see [Run changes](#run-changes) |
| `notify.changed` | `notify` | the notification settings changed: a `notify.set`, or a hand edit of `notify.toml` that a `notify.get` or `notify.set` adopted; `notify` is the `notify.get` result; sent to every subscriber, never dropped |
| `deck.progress` | `name`, `step`, `pdf` | a `decks.build` of the deck `name` reached `step`, always in this order: `validate`, `render`, `layout`, `print`, then `done` with `pdf`, the path written; a build that fails stops after the step that failed and sends no `done`; sent to every subscriber, never dropped |
| `terminal.gap` | `terminal`, `dropped` | that many outputs of the terminal were dropped here |
| `terminal.resync` | `terminal`, `seq` | replay subscribers only: reset your emulator; the terminal.output events that follow restart at `seq` |
| `ui.shown` | `ui` (`id`, `kind`, `rev`, `payload`, and `terminal` when known) | a panel was shown or shown again; sent to every subscriber |
| `model.changed` | `change` (a model event, with `change.seq`) | the persistent model changed; sent to every subscriber |

Events of one kind and terminal arrive in the order they happened. An `agent.state`
is reported after the output that carried it was read, but it can reach a client a
little before or after that output: do not rely on their relative order.

A `wait` whose client hangs up is dropped; the terminal keeps running.

## Backpressure

Each subscriber has a queue of 256 events. When it is full, the oldest
`terminal.output` becomes a `terminal.gap` in place (or is merged into the gap just
before it), so a slow client loses output, never order. `agent.state`, `terminal.exit`, `run.changed`, `notify.changed`,
`model.changed` and gaps are never dropped: a queue holding only those closes the connection instead.
A client that never reads never slows the core or the other clients.

## Diff watch

`review.watch` takes the repository holding `cwd`; a `cwd` that is not a repository, or
a connection that has not subscribed, is `bad_request`. While any connection watches a
root, core polls it once per second, so a root sends at most one `diff.changed` per
second, and two watchers of a root share one poller. The poller compares a fingerprint of
`git status --porcelain=v1 -z --untracked-files=all` plus the size and mtime of each
listed file (a second edit of an already modified file leaves the status unchanged).
`root` is the repository top level as git prints it. A hang-up drops the connection's
watches; the poller stops with the last watch. A watch ends with core (not persisted).
The polling cost on a large repository is unmeasured (hypothesis: it is acceptable).

## Run changes

`aval run --task` writes the run store from another process, so core looks at the store
once per second while at least one connection is subscribed and stops with the last one
(hypothesis: polling; the alternative is that command calling core on each transition).
A run that appears, whose record or `commit` changes, or whose file is deleted sends one `run.changed`
(`removed: true` for a deletion, `run` holding the last record), so a change reaches a
subscriber within about a second. A subscriber sees changes from its `subscribe` on, not
the runs that already existed: it calls `runs.ls` after subscribing.

## Replay and the lossless stream

A client that runs its own terminal emulator subscribes with `"replay": true`. Added
within version 1: a subscriber without `replay` is served exactly as above.

- **Sequence.** Each terminal counts the bytes it has printed. A `terminal.output`
  carries `seq`, the offset of its first byte (absent means 0), so the next event of
  that terminal must have `seq` equal to the previous `seq` plus the length of its
  decoded `data`. Any other value is a hole or a duplicate.
- **Replay on attach.** For each terminal it wants, core first sends the last
  `ReplayMax` bytes of its output as `terminal.output` events in chunks of at most
  32 KiB, starting at the `seq` of the oldest byte kept, then the live output with no
  gap and no duplicate. A terminal that exited, or was restored from disk, replays its
  saved tail, counted from 0 (the tail the model keeps is 16 KiB).
- **Resync, never a gap.** A replay subscriber's queue never turns output into
  `terminal.gap`. When it is full, the dropped outputs become one marker; when the
  client catches up, core sends `terminal.resync` with `seq`, then the replay buffer
  as `terminal.output` events from that `seq`, then the live output. Reset the emulator
  at `terminal.resync`. The client therefore never sees a hole in `seq` without a
  `terminal.resync` before it. Output between the loss and the replay buffer's first
  byte is not delivered: a slow client keeps the last `ReplayMax` bytes, not the
  whole history.
- **The bound.** `api.Options.ReplayMax` bytes per terminal, `api.DefaultReplayMax`
  (256 KiB) by default; core keeps up to twice that in memory per terminal. Measured
  with `go test ./internal/core/api -run xxx -bench Replay` (attach over the socket,
  connect and hello included, Apple M4): 16 KiB in 0.17 ms, 64 KiB in 0.46 ms, 256 KiB
  in 1.6 ms, 1 MiB in 16.8 ms, against the 50 ms bound. The default leaves about 30 times
  the headroom; 1 MiB also fits, with about 3 times. Not run: Linux and Windows.
- **Why resync and not blocking the PTY reader.** Both were measured with 32 MiB of
  output in 4 KiB writes. Resync: the producer takes 13 ms with a client that reads
  nothing and 17 ms with one that processes 139 MB/s; the client then holds the last
  bytes after 3 or 4 resyncs. Blocking (the reader writes each event to the client's
  socket and waits): a client that reads nothing stops the producer at once (under
  1 MiB accepted, then a 5 s write deadline), and the 139 MB/s client makes the
  producer take 416 ms, 25 times longer. A blocked reader stalls the agent and, as one
  reader feeds every subscriber, every other client, which the guarantee above rules
  out. Resync keeps it.

## Errors

| Code | When |
| --- | --- |
| `version` | `hello` with another protocol version |
| `handshake` | a first request that is not `hello` |
| `peer` | a connection from another user |
| `bad_request` | malformed JSON, missing params or an unknown method |
| `not_found` | no terminal or panel with that id; for `review.*`, no such changed file, comment or agent |
| `agent_busy` | `review.send` to an agent that is `working` or `blocked` |
| `ambiguous` | `review.send` with several agents and none named |
| `dirty` | `task.rm` of a worktree with uncommitted changes |
| `has_children` | `kill` of a terminal with live sub-agents and no `children`; `task.rm` of a worktree where terminals run |
| `not_running` | `send` to a terminal that has exited |
| `timeout` | `wait` or `ui.wait` ran out of `timeout_ms` |
| `stale` | `ui.answer` or `ui.wait` on a revision the panel has left |
| `spawn` | the command could not start (the terminal is recorded `exited` with 127) |
| `internal` | anything else; the message says what |

An error may carry `data` where its method documents one (`decks.build`, `task.rm`); a client that does not know it ignores it.

## Conformance

A client in any language is correct when it passes the conformance suite of this
repository, not when it shares Go code (ADR 0008, ADR 0011). The suite plays the core:

```
aval ctl conformance --protocol 1 -- <client command and arguments>
```

`--protocol` pins the version the client targets (an `aval` without a suite for it
fails). For each case the runner listens on a temporary unix socket, starts the client
command, plays the case's script and compares what the client printed. It prints `ok`
or `FAIL <case>: <reason>` per case and exits 1 when any fails.

The cases are JSON files in `internal/core/api/conformance/v1/`: `client` (what the
client does once connected), `script` (`recv` a request the client must send, `send`
a line the core sends, `close`) and `expect` (the lines the client must print). In a
`recv`, a string `"@name"` binds the value the client sent (its request id) and a
`send` repeats it; two names must bind different values, and a request id must be a
positive integer. A `recv` lists the fields the request must have; extra fields pass.

The client under test is a small adapter around the client library, run once per case
with `AVAL_CONFORMANCE_SOCKET` (the socket), `AVAL_CONFORMANCE_CASE_FILE` (the case
file) and `AVAL_CONFORMANCE_PROTOCOL`. It connects the way the library does, with the
handshake, and prints one JSON line to stdout for each step, then exits 0:

| Step | Line |
| --- | --- |
| connect | `{"connect": "ok"}`, or `{"connect": "error", "code": "<error code>"}` (`""` when the failure is not an error response) |
| each `{"call": method, "params": ...}` of `client` | `{"result": <result>}` or `{"error": {"code", "message"}}` |
| each `{"events": n}` of `client` | `n` lines `{"event": <the event as received>}`, in arrival order |

Protocol 1 covers the handshake (hello first, a refused version, a refused peer),
request ids, error shapes and the order of events. It does not yet check the params
and results of each method beyond `hello`, `ls`, `subscribe` and the errors above;
a case for a method is added with the method.
