# Changelog

All notable changes to aval. Versions follow [SemVer](https://semver.org): `vX.Y.Z`,
with `-rc.N` / `-beta.N` prereleases (see [docs/releasing.md](docs/releasing.md)).

Each release has hand-written notes in `docs/releases/`, in English (`vX.Y.Z.md`) and
Spanish (`vX.Y.Z.es.md`). The GitHub release body is those notes followed by the commit
list GoReleaser generates from conventional commits (see [docs/releasing.md](docs/releasing.md)).
This file keeps a short, dated summary per release and links the notes; the section
"Before v0.1.0" is the history before versions existed.

## v0.7.0 (2026-12-10)

[Release notes](docs/releases/v0.7.0.md) · [Notas en español](docs/releases/v0.7.0.es.md)

The core protocol gains what a desktop client needs, all within version 1 and with no breaking changes. `model` returns every workspace, tab, layout tree and pane and each `model.changed` carries a `seq`; `pane.split`, `pane.close`, `pane.move`, `pane.resize`, `workspace.new`, `workspace.rename`, `tab.new` and `tab.rename` change the layout (#409, #411; PRs #426, #428, #430). `resize` and a size on `run` set a terminal's PTY, and `run --restart` (`aval ctl run --restart`) brings a terminal back after a core restart. `agent.state` and `agents` carry `kind`, `msg` and `tool` of a blocked prompt, `ui.ls` lists the open panels, `terminal.exit` reports a program's end by terminal id, and `review.watch` with `diff.changed` reports changed uncommitted work (PRs #423 to #431). `hello` reports `build`, `methods` and `events` (#413, PR #434); the methods table grew from 22 to 35 rows, the events table from 6 to 8 and the conformance cases from 7 to 12 files. ADR 0008 is amended to the unix socket with JSON lines (#414, PR #433) and ADR 0011 records the GPUI spike go (PR #422). Fix: the Claude Code mods loader refused the relay mod for reading `$.model` as a value, so the mod now calls `$.model.fork` directly (PR #432). Dependencies: bubbletea 1.3.11, lipgloss 1.1.1, `golang.org/x/sys` 0.50.0 and `actions/setup-node` 7.2.0 (PRs #420, #421). Unrun: the relay live checks of #393 (the note written by `$.model.fork` is unverified on a live session), the cost of the diff poller on a large repository, and a hand run of the mod under the loader.

## v0.6.0 (2026-12-08)

[Release notes](docs/releases/v0.6.0.md) · [Notas en español](docs/releases/v0.6.0.es.md)

**One tag, three milestones:** v0.7.0 · Distribution (6 of 6 issues closed), v0.7.1 · Local observability (13 of 13) and four issues of v0.8.0 · Development workflow (#35, #36, #37, #53; #217, #393 and #395 stay open). Tag numbers follow semver from v0.5.0 and milestone titles are planning labels; the v0.4.0 entry's "no v0.6.x tags" was about milestones. `aval update --channel stable|main`, `--check` and `--rollback` replace the binary after checking its SHA256 and attestation, back up first and restore if `aval doctor` fails; `install.ps1` is a verified Windows installer, a ConPTY backend sits behind a `Pty` seam and `appdirs` resolves paths per system; `aval install --profile` and `aval profiles` add three install profiles; `docs/contract.md` and ADR 0018 define the public contract with `contract-v1` fixtures. `aval insights`, `aval history`, `aval lesson`, `aval insights --propose` and `--apply`, `aval bench` (5 groups) and `aval bugreport` read local history and health without network. The relay records the time and tokens of each relay, a handoff note, calibration and quality proxies, and `aval relay simulate` prices policies on local transcripts. The core protocol stays at version 1 and gains the `usage` method (usage per provider, Codex weekly limit). `aval init`, the `/changelog`, `/deps`, `/migrate` and `/standup` slash commands, `aval standup --json` and `aval eval` (9 scenarios) complete the workflow. There are no breaking changes. Unrun: the relay live checks and estimator bounds (#393), the quality pilot, live checks of the usage rows (#395), a real `aval update` against a published release, Windows by hand, and the Herdr removal (#217).

## v0.5.0 (2026-12-07)

[Release notes](docs/releases/v0.5.0.md) · [Notas en español](docs/releases/v0.5.0.es.md)

The core for aval desktop (milestone v0.5.0 · core for aval desktop: #215, #216, #218, #219). Clients that run their own terminal emulator subscribe with `replay` and get a lossless, sequenced stream with `terminal.resync` instead of gaps; core tracks agent state transitions, orders agents by urgency with their spend (`agents`, `focus`) and notifies when one is blocked or done (`notify.toml`); six `review.*` methods read the uncommitted diff, keep line comments and send them to an agent (`internal/diffreview`); and `aval ctl conformance` checks a client in any language against 6 protocol cases. For Codex, `aval relay appserver` is a second client of the app-server, the hook dialect is verified after spike C1, and `aval sync` writes `model_auto_compact_token_limit` while the relay is on and removes it when off. The protocol stays at version 1 and there are no breaking changes. Removing Herdr (#217) moved to v0.7.1; spike A1 and the `aval acp` proxy behind a real editor are unrun (#324).

## v0.4.0 (2026-12-07)

[Release notes](docs/releases/v0.4.0.md) · [Notas en español](docs/releases/v0.4.0.es.md)

aval core runs an agent on a plan task in its own worktree (`aval run --task`), with per-task worktrees and ports, sub-agents with a parent and a generative UI MCP server; the single configuration model renders for Claude Code, Codex, Gemini CLI, OpenCode and Pi (`aval agents matrix`); `aval memory` keeps the agent's memory in an own SQLite store behind a port; RTK and code-review-graph stay behind ports (`aval bench context`); `aval lint` replaces agnix; and the context relay reaches any runtime with MCP, ten agents through hook dialects, and ACP agents through `aval relay run` and `aval acp`. **One tag, three milestones:** this release ships v0.4.0 · aval core, v0.6.0 · Agent adapters and ports and v0.6.1 · Relay on every runtime, so there will be no v0.6.x tags; aval desktop ships later as v0.5.0 from its own repository, and its core side ships here as aval v0.5.0. Hook dialects, in-place runtime profiles, the ACP proxy and the Codex app-server client are unverified against the real programs (follow-ups #321 to #324).

### Features

- **run:** `aval run --task odd/tasks/f.md[#T3]` makes the task's worktree (`.worktrees/f-t3`), starts the agent (`--agent`, default `claude`) there with the task, the AGENTS.md pointer and the completion criterion, follows its agent states and exit, and notifies once when it is done or blocked; runs persist one file each in `~/.local/state/aval/runs/`, a task already running is refused, `--list`, `--stop <id>` and `--clean` (only worktrees with no changes) manage them, and it never ticks a checkbox or commits (#46)
- **core:** per-task worktrees and sub-agents with a parent: `aval ctl task new <name> [--base b]`, `task ls [--json]` and `task rm <name>` create or reuse `.worktrees/<name>`, copy the ignored `.env` files and give it a port (3100 to 3599, distinct and stable in its `.env.local`), and remove it only when clean, deleting the branch only when merged; `aval ctl run --parent ID --workspace ID` records which agent started which (persisted), and `kill` refuses a terminal with live sub-agents, listing them, unless `--children`. The core serves `task.new`, `task.ls` and `task.rm`, still protocol version 1; `wt` in zsh now calls `aval ctl task` (#14)
- **core:** `aval ctl ui-mcp`, a stdio MCP server with the `aval_ui` tool for five generative UI kinds (`review`, `checklist`, `kanban`, `form`, `table`), over `ui.show`, `ui.answer` and `ui.wait` in protocol version 1; `aval sync` registers it as `aval-ui` with Claude Code and the generated Pi configuration carries it (#220)
- **agents:** Codex, Gemini and OpenCode adapters next to Claude Code and Pi, `aval agents matrix [--json]` and the generated `docs/agents-matrix.md`; every adapter renders in each generation, within a one second budget. The OpenCode adapter is unverified against the CLI (#10)
- **memory:** `aval memory save|search|context|summary|export|import` behind a `Store` port with an in-memory reference, an Engram adapter and an own SQLite store with FTS5 (pure Go, the default; `--store engram` or `AVAL_MEMORY_STORE=engram` selects Engram), lossless versioned JSONL in both directions; ADR 0015 (#7)
- **context:** `OutputFilter` and `CodeGraph` ports with RTK, code-review-graph and passthrough adapters; the `rtk-rewrite` hook asks `rtk` one question per call; `aval bench context` measures bytes and latency of the filter over a fixed corpus; ADR 0016 (#6)
- **lint:** `aval lint [path] [--json]` validates the agent configuration offline: `SKILL.md` frontmatter, broken relative Markdown links, `aval` hooks and commands in `settings.json`, MCP files and duplicated sections in `AGENTS.md` and `CLAUDE.md`. It replaces `npx agnix`: no Node, no network, and `go test ./...` runs it on this repository. The `agents` step of `aval dev check` is gone (#5)
- **relay:** the universal relay floor (#67): `aval relay mcp`, a stdio MCP server with the relay and job tools, resources and a `continue` prompt; `aval relay resume --print`; the relay rules block generated from `config/shared/relay-rules.tmpl`, sized by tier and covered by `aval rules sync --check`; and `aval job run|attach|status|tail|kill|list`, durable jobs that outlive the chat
- **relay:** the Claude Code mod asks `aval relay compact` at the end of a turn and compacts with `$.session.compact()` when the policy says so; a Windows owner lookup through a toolhelp snapshot. Unverified in a live session (#65, #321)
- **relay:** spike-gated profiles for Pi, OpenCode, Kilo Code, Hermes and OpenClaw in `internal/relay/runtime`; no shim ships and each runtime stays at the floor tier until its spike passes (#68, #322)
- **relay:** `aval hook relay <agent> <event>` and a hook dialect for Codex, Qwen Code, Cursor, Copilot, Gemini CLI, Kimi Code, Windsurf, Antigravity, Kiro and Trae; `aval relay enable` writes the hooks of each installed agent but Antigravity, Kiro and Trae and needs no Claude Code, `disable` removes them, and `aval relay doctor` lists the no-early-trigger limit. All ten stay at the floor tier, unverified (#69, #323)
- **relay:** `aval relay run [--task <text>] [--approve] -- <agent command...>` drives an ACP agent headless and relays at the threshold into a new session; `aval acp -- <agent command...>` proxies an editor's agent with a stable session id; a Codex app-server client with no command yet; ADR 0017 (#70, #324)

### Fixes

- **plan-gate:** a plan written in a linked worktree is judged by itself
- **core:** git's forward-slash paths are read correctly on Windows
- **dev:** `aval dev` targets the checkout of the working directory, not the recorded install path

### Maintenance

- **go:** the module requires Go 1.26, needed by the pure Go SQLite driver

## v0.3.2 (2026-12-07)

[Release notes](docs/releases/v0.3.2.md) · [Notas en español](docs/releases/v0.3.2.es.md)

Secrets by name with a manifest, dev and prod environments, output scrubbing and a push to Dokploy; a guard policy with levels, presets and `aval guard why`; a hub view for secrets and guard levels; per-repo notes; and an early, incomplete look at aval core (the model, the PTY layer, `aval ctl`, protocol version 1) for v0.4.0. **Breaking:** the design pipeline (`aval design`, the `design-gate` and `design-shot-stop` hooks) is removed.

### Breaking

- **design:** the design pipeline is retired: `aval design ack|gate`, the `design-gate` and `design-shot-stop` hooks and the OpenCode design-gate plugin no longer exist; `aval shot` and `.agents/DESIGN.md` stay

### Features

- **core:** `internal/term/pty`, a program on a PTY that outlives its clients, a bounded scrollback ring with absolute offsets and an OSC 7501 agent-state parser; the spike passed on an absolute criterion (p95 key-to-echo 0.154 to 0.228 ms, 100 of 100 disconnections and transitions; `docs/decisions/2026-12-07-core-pty-spike.md`); the OSC 7501 byte format is provisional (#11, #234)
- **core:** `aval ctl serve` runs aval core on a private unix socket (0600, same-user peer check, one instance per state dir through a lock, JSON lines with a versioned handshake); `aval ctl run [--bg]`, `send`, `wait [--timeout]`, `ls [--json]` and `kill` drive its terminals, with exit codes 2 for usage, 3 when no core runs and 124 when `wait --timeout` runs out; subscribers get `terminal.output`, `agent.state` (once the PTY layer reports it) and `model.changed` events, each kind in order per terminal, through a bounded queue that turns dropped output into `terminal.gap` markers and never drops a state; each terminal runs on its own PTY and `kill` ends its process group (#13, #11, `docs/core-protocol.md`)
- **secrets:** `.aval/secrets.manifest` entries take a `dev:` or `prod:` prefix (unprefixed lines stay in every environment, and a manifest without prefixes reads and saves as before); `aval secrets exec --env dev|prod` injects the entries of that environment, `dev` by default, and refuses a name listed only under another one; the guard rule `secrets-prod` asks before `aval secrets exec --env prod` by default, a repo policy can only tighten it, and the `run` auto-wrap stays `dev` (#184)
- **lessons:** `secrets-by-name` teaches agents to refer to secrets by name only: `aval secrets exec` or a declared `run` prefix, `aval secrets request NAME` when one is missing, `aval secrets scan` for hard-coded ones; `aval hook lessons` injects it when a call touches `.env` files, `.pem`/`.key` files, or a command reads `.env` or prints a token, secret, API key or password variable
- **secrets:** `aval secrets push dokploy --url URL --app ID [--env dev|prod]` sets the manifest's variables (dev by default, prod-only names only with `--env prod`), with their keychain values, on a Dokploy app; it reads the app's environment first and keeps every other variable, takes the API key from the keychain (`DOKPLOY_API_KEY`), allows `https` only (plain `http` to localhost), prints names only, and the guard rule `secrets-push` asks before an agent runs it (ADR 0014)
- **core:** `internal/core/model`, the persistent model of aval core: workspaces, tabs, panes and terminals, a layout tree with pure split, close, move and resize, an atomic snapshot plus a synced journal under `$XDG_STATE_HOME/aval/core/`, and restore after a restart (non-restartable terminals come back `exited` with their last 16 KiB of output); an unknown snapshot version is refused with `ErrUnknownVersion` and left on disk (#12, `docs/architecture/core-model.md`)
- **secrets:** `aval secrets exec` appends a value-free entry (UTC time, `CLAUDE_CODE_SESSION_ID`, command base name, secret names) to a private 0600 `secrets.log` before the command starts, and `aval secrets log [--limit N]` prints the last runs, newest last; a failed write is reported once on stderr and never stops the command
- **hub:** a Secrets entry (`e`) lists the project's declared secrets as in the keychain, pending or missing (names only, never a value) and each guard rule's effective level; a level changes only after a confirm on Cancel that names the undo, and a level the project policy set stays locked (ADR 0012). Opening it writes nothing
- **secrets:** `aval secrets request NAME "<why>"` marks NAME pending in `.aval/secrets.manifest` (`# pending: <why>`, no value stored) and prints one line telling the person to store it; `aval secrets exec` refuses a pending name with an error naming it, and `set`, `gen` or `capture` drops the mark. `aval secrets gen NAME [--length N]` stores a random `[A-Za-z0-9]` value (default 32, 16 to 4096) and `aval secrets capture NAME -- cmd` stores the command's stdout (at most 1 MiB, nothing on failure); neither prints the value, and both record NAME in the manifest
- **secrets:** `aval secrets scan` lists the env vars a project reads (`process.env.X`, `os.Getenv`/`os.LookupEnv`, `.env.example` keys, `${X}`/`$X` in compose files) that neither the manifest nor the keychain provides, each with `path:line` and the `aval secrets gen` or `aval secrets request` command to provide it; names only, never a value
- **secrets:** `{{secret-file:NAME}}` in the argv of `aval secrets exec` becomes the path of a 0600 temp file holding the value, removed when the command ends (also on error or SIGINT/SIGTERM); aval stays the parent and scrubs the output
- **guard:** rule `secrets-push`, `ask` by default (`aval guard level` changes it), for a command that sends a protected file to a remote host (`curl -d @.env`, `scp`, `rsync`) or stores a secret remotely (`gh secret set`, `wrangler secret put`, `kubectl create secret`)
- **guard:** `aval guard preset strict|balanced|relaxed` sets the level of every rule in the private policy in one step (terminal only; the guard denies it from an agent's Bash); a project policy still only tightens, and `secret-read`, `env-dump` and `guard-write` stay `deny` in every preset
- **secrets:** `aval secrets exec` scrubs injected values from the output: when stdout or stderr is not a terminal it stays as the parent, forwards SIGINT/SIGTERM, keeps the child's exit code and replaces each injected value with `[secret:NAME]` in every non-terminal stream (values under 4 bytes are not scrubbed and are named on stderr)
- **secrets:** `.aval/secrets.manifest` maps env VAR to keychain NAME (names only); `aval secrets exec -- cmd` with no names injects the manifest, and `aval secrets import [.env]` moves the values into the keychain, writes the manifest, saves a redacted 0600 backup under `~/.aval-backup/secrets` and removes the `.env`
- **guard:** `aval guard why <command>` prints the rule, level and layer that decide a command; `aval guard allow --last` allows the last denied command (terminal only; a redacted record is refused)
- **guard:** a deny keeps its rule and the command in a private 0600 `guard.last-deny` (secret-looking words replaced by `***`, replaced on each deny, written on the deny path only)
- **guard:** `aval guard list|protect|level|allow` reads and edits the private policy and allow-list (atomic write, English and Spanish output); writes need an interactive terminal, and the guard rule `guard-write` denies them from an agent's Bash
- **guard:** a policy file (`guard.policy`, private global plus `.aval/guard.policy` in the repo that can only tighten) sets `deny|ask|allow` per rule and adds protected paths to the secret-read rule; `ask` is `permissionDecision: "ask"` on Claude Code and a block with a reason on OpenCode; an invalid file never relaxes (ADR 0012)
- **guard:** `config/opencode/plugin/guard.ts` runs `aval hook guard` before every OpenCode `bash` call and throws the deny reason; no rule logic in TypeScript, fail-open without the binary
- **bench:** `aval bench [--runs N] [--only hooks|statusline] [--json]` runs guard, rate-guard, plan-gate, lessons, fmt, done-gate and the status line in a temporary HOME and exits 1 when a p95 is over its budget; zsh startup, `doctor` and `sync` follow in a later change (#31)
- **notes:** `aval notes` keeps short per-repo notes (`next`, `gotcha`, `decision`) in `.aval/notes.md`, git-ignored; the session start shows the live ones, and a note whose evidence file is gone, older than 60 days or past 25 entries or 2 KB is dropped; text that looks like a secret is refused
- **secrets:** `aval doctor --security --fix` rewrites literal http/sse headers to `headersHelper` plus `aval secrets headers <server>`, and secret flag arguments to the `{{secret:NAME}}` placeholder that `aval secrets exec` expands
- **secrets:** the `integration` build tag runs against the real Secret Service on Ubuntu and the Credential Manager on Windows in CI; `AVAL_REQUIRE_STORE` turns a missing store into a failure instead of a skip
- **secrets:** benchmarks for `secrets get`, `secrets exec`, the doctor migration of ten servers and one real-store `Get`, with the in-memory ones gated at 50 ms, 50 ms and 1 s by `tests/secrets_budget_test.go`

### Fixes

- **guard:** new rule `env-dump` denies `printenv`, a bare `env` or `set`, and `echo`/`printf` of a variable; `secret-read` now covers `python -c`, `node -e`, `awk`, `sed`, `xxd`, `source` and `.`, and `aval secrets get --show` and `aval secrets headers` in Bash
- **secrets:** `aval secrets get --show` and `aval secrets headers` refuse when stdout is not a terminal; `headers` also runs for the Claude Code `headersHelper`, which sets `CLAUDE_CODE_MCP_SERVER_NAME`
- **plan-gate:** in a linked git worktree, such as an agent's, the gate takes the active plan and its deck from the main checkout; a fresh checkout gave every plan the same mtime, so it blamed an unrelated plan (#165)
- **hooks:** `rtk-rewrite` and `done-gate` start no process on their no-op path; `tests/hook_spawn_test.go` guards every hook
- **docs:** `tests/docs_paths_test.go` fails on a path named in AGENTS.md, DESIGN.md, ARCHITECTURE.md or README.md that does not exist

## v0.3.1 (2026-11-29)

[Release notes](docs/releases/v0.3.1.md) · [Notas en español](docs/releases/v0.3.1.es.md)

Patch for the experimental relay (off by default).

### Fixes

- **relay:** the mod leaves subagent `session.compact`, `session.measure` and `prompt.submit` events to Claude Code; a subagent compaction was read with the main thread's usage and replaced with the main session's capsule
- **relay:** boundary clears are logged to `aval relay log` with trigger `boundary` and action `clear`
- **relay:** `aval relay compact` never answers replace on a reading that frees under 20000 tokens or is smaller than the messages it should hold

## v0.3.0 (2026-11-28)

[Release notes](docs/releases/v0.3.0.md) · [Notas en español](docs/releases/v0.3.0.es.md)

First stable release of the native harness core. Summary of `main` since rc.9; the relay stays experimental and off by default (`AVAL_RELAY`).

### Features

- **guard:** `aval hook guard`, a PreToolUse Bash guard with a tokenizer, rules for `rm`, force push, SQL, prune, pipe-to-shell and secrets, wrapper unwrapping, a private allow-list and a 10 ms budget
- **secrets:** `aval secrets set, get, list, rm and exec` over macOS, Linux and Windows keychain adapters; `aval doctor --security --fix` moves inline MCP tokens into the keychain
- **agentcfg:** a single configuration model, the Adapter interface and contract suite, the Claude Code adapter (`aval sync` renders through it) and the Pi adapter
- **generations:** immutable content-addressed generations built and activated by `aval sync`, with `aval generations build, list, diff, activate, rollback, pin, unpin, prune and consumer`, an append-only history and a doctor check that re-hashes the active one
- **usage:** `aval usage` with `--by`, `--window`, `--json`, `--check` and plan share from the rate limits the status line keeps
- **skills:** `aval skills` lists cost and use, creates, moves and switches skills
- **dev:** `aval dev check` runs what CI runs, and CI calls it; `docs/cli.md` is generated from the command table
- **shot:** `aval shot` captures and audits a page at several widths over CDP, replacing `shot.mjs`
- **hooks:** `AVAL_HOOK_PROFILE` minimal, standard or strict; `aval hook done-gate`, a Stop gate that checks the diff and blocks once (the TypeScript and Python paths are unverified on real projects)
- **mcp:** `aval mcp` lists servers with token cost and use, probes, recommends and switches them
- **guard:** `FuzzGuardCommand` holds a deny under `sh -c`, variables and spacing
- **relay:** clear at commit and plan-task boundaries, a capsule across `/clear`, a cold-cache advisor, exact token reading, `aval context floor` and `aval relay doctor`

### Fixes

- **doctor:** the skills check skips dot-directories
- **usage:** the price table follows the official pricing page and drops what it does not list
- **context:** the Claude project dir is encoded like Claude Code on every OS
- **devmode:** tree hashing skips vanished entries; hook latency tests gate on the fastest run

## v0.3.0-rc.9 (2026-11-24)

[Release notes](docs/releases/v0.3.0.md) · [Notas en español](docs/releases/v0.3.0.es.md)

### Features

- **relay:** a system notification after each relay (`aval relay notify`, started by the mod without waiting): osascript on macOS, notify-send or an OSC 9 sequence on Linux, a PowerShell toast on Windows and WSL; `AVAL_RELAY_NOTIFY=0` turns it off
- **statusline:** a `relay N` segment, the relays of the repository in the last 12 hours

### Maintenance

- **relay:** a metric records its repository; the status line reads `metrics.jsonl` under a pinned contract; `statusline.Render` leaves the complexity allowlist

## v0.3.0-rc.8 (2026-11-24)

[Release notes](docs/releases/v0.3.0.md) · [Notas en español](docs/releases/v0.3.0.es.md)

### Features

- **relay:** `aval relay status` and `aval relay log`, with `--json`: whether the relay is on, its tier, the reading source and its error bound, the pause, and every applied relay from `metrics.jsonl`, which `aval relay commit` now writes

### Maintenance

- **relay:** `relay.NotifyText`, the notification text of every delivery tier, golden-tested; tier names and the error bound of a reading source

## v0.3.0-rc.7 (2026-11-24)

[Release notes](docs/releases/v0.3.0.md) · [Notas en español](docs/releases/v0.3.0.es.md)

### Features

- **relay:** a fallback ladder for the context relay: a steered native summary when aval is down or a relay would gain nothing, `aval hook relay-precompact` and `relay-sessionstart` when the mod does not load, and a new session from the note when the chain reaches its limit (`AVAL_RELAY_MAX_CHAIN`, default 5)

### Fixes

- **relay:** only automatic and `/compact` compactions are relayed; the note no longer takes Claude Code's own summary, a slash command or a wrapped note for a request, and keeps the request in flight

### Maintenance

- **relay:** `relay.Ladder`, the `claudehook` transcript adapter and one `relay.IsRequest` rule for both Claude Code adapters

## v0.3.0-rc.6 (2026-11-24)

[Release notes](docs/releases/v0.3.0.md) · [Notas en español](docs/releases/v0.3.0.es.md)

### Features

- **relay:** an experimental context relay for Claude Code, off by default: `aval relay enable` loads a mod that answers a compaction with an aval note and the latest messages, through `aval relay compact`; `aval relay pause`, `resume` and `disable`

### Maintenance

- **relay:** `internal/relay`, the I/O-free relay core (policy, brakes, tiers, estimator, tail, note, work ledger, protocol v1), and its state, Claude Code and repository adapters
- **adr:** ADR 0001 allows plumbing-only runtime shims; ADR 0002 adds `internal/relay` as a leaf

## v0.3.0-rc.5 (2026-11-23)

[Release notes](docs/releases/v0.3.0.md) · [Notas en español](docs/releases/v0.3.0.es.md)

### Fixes

- **release:** an older release published late never moves the npm `latest` or `next` tag

### Maintenance

- **release:** release candidates, patches and minors after 1.0 publish without approval; only the first stable release of a breaking line waits for the owner

## v0.3.0-rc.4 (2026-11-23)

[Release notes](docs/releases/v0.3.0.md) · [Notas en español](docs/releases/v0.3.0.es.md)

### Features

- **fmt:** `aval hook fmt` formats the file an agent just edited with the project's own formatter, synchronously after Edit and Write (#25)

### Maintenance

- **harness:** the gentle-ai hooks, markers, formula and review ledger contracts are removed, and a test keeps them out (#4)
- **adr:** ADR 0007, a hook may start an already resolved tool under a timeout, never on its no-op path; dated amendment in `AGENTS.md`

## v0.3.0-rc.3 (2026-11-23)

[Release notes](docs/releases/v0.3.0.md) · [Notas en español](docs/releases/v0.3.0.es.md)

### Features

- **deps:** `aval deps` lists every external tool aval relies on, by layer, with what happens when it is missing and the issue that plans to replace it (#3)
- **doctor:** a `deps` row checks the inventory; a missing `git` fails the doctor (#3)

### Maintenance

- **cli:** usage summaries come from a table and standalone commands leave `dispatch`; `doctor.go` rendering moves to its own file

## v0.3.0-rc.2 (2026-11-23)

[Release notes](docs/releases/v0.3.0.md) · [Notas en español](docs/releases/v0.3.0.es.md)

### Features

- **deck:** the brand fonts are embedded, a deck needs no network (#73)

## v0.3.0-rc.1 (2026-11-23)

[Release notes](docs/releases/v0.3.0.md) · [Notas en español](docs/releases/v0.3.0.es.md)

### Features

- **plan-deck:** the OpenCode plugin enforces the plan gate through `aval hook plan-gate` (#72)

## v0.2.4 (2026-11-23)

[Release notes](docs/releases/v0.2.4.md) · [Notas en español](docs/releases/v0.2.4.es.md)

### Fixes

- **deck:** the plan gate denies files whose name starts with two dots

### Maintenance

- **fuzz:** `FuzzHookInput` over every JSON hook and `FuzzPlanGatePath` against an independent oracle (#45 remainder)
- **ci:** a 20 s fuzzing pass per fuzz target, the corpus kept as an artifact (#45)
- **release:** stable patches publish without approval

## v0.2.3 (2026-11-23)

[Release notes](docs/releases/v0.2.3.md) · [Notas en español](docs/releases/v0.2.3.es.md)

### Fixes

- **design:** the render reminder of the Stop hook blocks once per UI edit on Linux too

### Maintenance

- **deps:** a dependency budget in `docs/dependencies.md`, kept true by a test; two unused OpenCode npm dependencies removed (#58)
- **arch:** a one-page `ARCHITECTURE.md`, kept true by a test (#57)
- **code:** size and complexity limits with an allow-list that can only shrink (#59)

## v0.2.2 (2026-11-23)

[Release notes](docs/releases/v0.2.2.md) · [Notas en español](docs/releases/v0.2.2.es.md)

### Fixes

- **lessons:** trigger globs always compile, match non-ASCII literals, and bodies keep whole characters (#45, lessons slice)
- **sync:** permission globs match non-ASCII literals

## v0.2.1 (2026-11-23)

[Release notes](docs/releases/v0.2.1.md) · [Notas en español](docs/releases/v0.2.1.es.md)

### Fixes

- **release:** `aval release promote` tags the rc commit after `main` has moved on, refuses an rc that is not on `origin/main`, and lists the commits after the rc with a warning when one changes shipped code (#79)

## v0.2.0 (2026-11-23)

[Release notes](docs/releases/v0.2.0.md) · [Notas en español](docs/releases/v0.2.0.es.md)

First published as `v0.2.0-rc.1` the same day and checked by hand; the stable release ships the same code.

### Breaking changes

- **cli:** bare `aval` no longer installs; `aval install` is the explicit subcommand. The flag-only form still installs with a deprecation notice, and unknown commands fail

### Features

- **deck:** `aval deck build|check|example` renders a plan as a local PDF deck; the plan gate denies edits until the active plan has a deck, and the `plan-deck` skill teaches agents to write it
- **cli:** the repository resolves from `--repo`, `AVAL_REPO`, the location `aval install` records, the working directory or the executable

- **hub:** bare `aval` on a terminal opens a hub with the wordmark, a status panel (version from the update cache, repo, doctor, last backup, theme) and nine views in four groups: Install, Update, Sync, Doctor, Backups, Uninstall, Settings, Dev sandbox and About. Opening it writes nothing and makes no network calls
- **hub:** every write goes through preview, confirm, run and result; destructive confirms open on Cancel and name their safety net
- **hub:** interactive doctor with safe fixes, backups with a typed restore preview, an uninstall preview, an update view that fetches a preview and re-applies, and a sync preview
- **ui:** terminal wordmark generated from the brand geometry, with a Unicode and an ASCII tier
- **ui:** installer overhaul: select screen previews what happens to each file, inline failures with a graceful stop, a done screen with evidence and undo, and a help overlay generated from the key map
- **ui:** welcome screen that finds or clones the repository
- **ui:** shared frame, lockup and breakpoints; the colour is on the state glyph only
- **ui:** themes (aval brand, terminal, mono and community themes) and a settings view with live preview
- **i18n:** the hub, the installer and the human output of the CLI are translated into English and Spanish; `language = auto|en|es`, `--lang` and `AVAL_LANG` choose it, falling back to `LC_ALL`, `LC_MESSAGES` and `LANG`. `--json`, hooks, the statusline, logs and generated files stay English. Text that comes from the core packages (doctor check messages, plan labels, sync warnings, install error reasons) is not translated yet
- **config:** `aval config list|get|set|path`; theme, glyph, motion and update settings reach every surface
- **cli:** grouped, branded usage with a first-run hint, and styled status output for doctor and headless install
- **backup:** runs record their origin
- **hook:** `aval hook rate-guard` denies a Bash batch (loop, xargs/parallel, `-P`, more than 3 URLs or a URL list) of HTTP requests to hosts that ban the client IP after rapid requests, and is registered for Bash tool calls

### Fixes

- **install:** quitting `aval install` writes nothing, and without a terminal it stops with a clear error
- **cli:** sync rollback reports its backup id
- **ui:** safety lines wrap instead of truncating, the uninstall preview scrolls long lists, hub spinners honour the motion setting, and re-apply commits its backup run when it closes

## Before v0.1.0

The moving `latest` tag and its "Latest build" release, which every push to `main` used to
update, were deleted when v0.1.0 shipped. Only annotated `vX.Y.Z` tags remain.

### Breaking changes

- group internal packages by domain and move skills to the root
- port the bash test suites to go test
- port installers, scripts, skill helpers and doc generators to Go
- remove vendored upstream (gstack, p87, ui-ux-pro-max)
- **installer:** rename the installer to aval

### Features

- **update:** notice follows the build's npm channel; dev builds never nag
- **cli:** aval version and aval release (status, next, tag, patch|minor|major|rc|beta|promote)
- **release:** SemVer model, conventional-commit bumps, notes and guarded tag cutting
- **tmux:** port tmux helpers and Ghostty launcher to aval tmux
- **herdr:** diff-review mod - comment on diff lines and send them to the agent
- **hooks:** port Claude hooks and design-ack to aval hook subcommands
- **design:** native aval design gate and design ack commands
- **herdr:** version herdr-app keys; cmd-shift-g opens lazygit, cmd-shift-o the branch PR
- **claude:** aval statusline and SessionStart repo-profile hook
- **zsh:** wt (worktree per task with its own .env and port) and forrepos
- **claude:** /fix-ci, /pr-feedback, /debug and /gentests commands
- **install:** verify the downloaded binary against SHA256SUMS before running it
- **update:** add --dry-run preview of managed paths and manifest changes
- **doctor:** add --security checks with allow-list suppression
- **security:** deny secret reads and make the overlay unable to narrow denies
- **cli:** aval restore and aval uninstall
- **review:** aval review assess sizes a review from git alone
- **sync:** transactional sync with automatic restore and crash recovery
- **budget:** aval budget reports always-on context and hook latency
- **backup:** run directories with manifest, restore, pin and retention
- **lessons:** path-triggered lessons hook instead of always-on rules
- **sync:** add --check drift mode and warn on it in pre-push
- **cli:** aval doctor and aval sync commands
- **doctor:** offline health checks for links, hooks, agents, skills, plugins and settings
- **sync:** private overlay with a settings fragment and a links manifest
- **sync:** merge repo-managed Claude settings and mirror shared agent rules
- **macos:** version the productivity defaults
- **claude:** /progreso and /cierre commands
- **zsh:** up/down, waitfor, gp, rd and clear/exit typo aliases
- **macos:** copy every screenshot to the clipboard and keep the file
- **design:** verify UI work by rendering, with shot.mjs and a once-only Stop hook
- **design:** replace the transcript scan with a design-ack marker gate
- **omniwm:** drop the focus border and scroll columns with Hyper+Shift
- **omniwm:** version the config with Caps Lock as Hyper
- **tmux:** pick a Linux clipboard backend in the paste router
- **tmux:** render the status bar on Linux
- **brew:** version a Brewfile of everything installed on purpose
- **git:** refuse pushes that carry employer material or secrets
- **readme:** neutral grey logo cards with each logo adapted to them
- **brand:** present the hero as a brand lockup
- **brand:** rebuild the hero on a Swiss grid with the mark made of checks
- **brand:** rebuild the hero as a guilloché certificate
- **brand:** draw the aval mark and wordmark
- **scripts:** reap orphaned test processes left behind by killed runs
- **docker-space-optimizer:** fstrim the Kiri VM disk after pruning
- **kiri:** add idempotent kiri-up and bound the multiarch BuildKit cache
- **herdr:** version hc reviewer and implementer templates
- **skills:** add herdr skill and always-on Herdr workspace rule
- **skills:** replace OrbStack skills with Kiri
- **skills:** make Lightpanda the default headless browser
- **orca:** version Orca's declarative config, guard its secrets
- **docker:** make OrbStack the only Docker runtime
- **skills:** add readme-portal skill
- **commands:** add agy command to dispatch tasks to Antigravity CLI
- **skills:** sync gentle-ai shared skills and orchestration contracts
- **skills:** add mac-disk-cleanup skill
- **design:** ban native controls and vendor the refactor half of the pipeline
- **opencode:** port the design gate and share one blocking rule set
- **design:** replace the advisory pipeline with gates that measure
- **claude:** make the Laws of UX step 0 of the design pipeline
- **claude:** enforce the design pipeline with a PreToolUse gate
- **claude:** gate session end on the project's verify command
- **sdd:** challenge the premise and force alternatives before proposing
- **gstack:** vendor fifteen patched skills from the pin
- **gstack:** strip colliding doctrine out of upstream skills
- **npm:** publish the installer to npm on every push to main
- **installer:** cross-platform TUI for macOS, Linux and Windows
- **paste:** make cmd+v handle images and text alike
- **ghostty:** paste clipboard images with a cmd chord
- soften the diff colours and version Claude Code themes
- home-row and cycling shortcuts for moving between splits
- keep the sidebar tree in sync without depending on the shell
- version the remaining home configs
- version zshrc and terminal tool configs, with secrets split out
- guard against committed credentials, follow cwd in the sidebar
- open sidebar files in nano so Ctrl+X closes them
- close files opened from the sidebar with Alt+w or prefix+k
- coloured segment status bar with CPU, GPU, RAM, clock and date
- version Claude Code and OpenCode agent configuration
- add terminal environment dotfiles with tested tmux file sidebar

### Fixes

- **npm:** fail the package build when a platform binary is missing
- **tmux:** exec the editor in open-file windows so Linux panes report it
- **manifest:** drop the untracked config/opencode/plugins source
- **doctor:** a secret read at launch ("$(security ...)") is not an inline secret
- **install:** seed ~/.claude/settings.json as a file owned by aval sync, never a link
- **opencode:** mirror scoped lessons into AGENTS.md, since OpenCode has no lessons hook
- **doctor:** do not report support dirs as incomplete skills
- **agents:** use model aliases instead of retired or OpenCode-style IDs
- **design:** render with any installed Chromium browser; record what Lightpanda can and cannot draw
- **claude:** hide attribution, drop dead hooks, add rules for recurring failures
- **readme:** put the content hash in image file names
- **readme:** version image URLs by content hash
- **pins:** move pins out of vendor/, which Go reserves
- **kiri-health:** detect Docker Desktop's socket helper hijacking /var/run/docker.sock
- **tests:** bound the yazi introspection probe so it cannot hang in a headless pty
- **design:** scan tool inputs for the design-pipeline checklist
- **claude:** restore owner rules and move gentle-ai orchestration on demand
- **design:** close the user-authored checklist hole and un-rot ui-ux-pro-max
- **claude:** the design gate also scans subagent transcripts
- **claude:** disable the UX plugin that collides with frontend-design
- **tests:** give the tmux e2e blocks their own socket, not a killed one
- **tmux:** only set the Homebrew shell when that binary exists
- **tests:** stop the runner hanging on a suite that leaves a process behind
- **ci:** install gitleaks from its declared module path
- **ci:** install the dotfiles before running the shell suites
- **ci:** install sd, and fail loudly when a test tool is missing
- **npm:** pass publish paths as ./dir and skip existing versions
- **paste:** resolve tmux by path so the router survives run-shell
- **terminal:** restore Option characters and clipboard copy
- give each Ghostty tab its own tmux session
- each window's sidebar starts in its own directory
- reference the Engram token by env var instead of embedding it
- enable tmux passthrough for yazi, open files in a new window
- resolve the sidebar command by absolute path so the pane survives
- resolve tmux by absolute path in scripts, add clickable sidebar button
- move sidebar off M-e, which a Spanish layout never delivers
- resolve tmux by absolute path so Ghostty can start
- link skills individually and quarantine backups

### Performance

- **zsh:** cut interactive startup from 114 ms to 39 ms
- **claude:** disable the warp plugin and register the no-sdd suite
- **claude:** drop SDD hooks and stop re-indexing from blocking edits
- **claude:** move 35KB of always-on instructions into on-demand skills
- cut the per-session overhead by 75% for many-session use
- start tmux with Ghostty and cut status bar cost by 300x

