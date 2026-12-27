# Architecture

aval is one Go binary, `cmd/aval`, over packages grouped by domain in `internal/`. This page is the map. The rules behind it are [ADR 0002](docs/adr/0002-internal-layering.md) and the generated [architecture model](docs/architecture/model.md); `go test ./tests/ -run Architecture` enforces both, and keeps this page in step with the tree.

## Package map

Layers, from the top: `cmd/aval` may import anything; `ui/cli` sits on `ui`, `ui/caps` and `i18n`; `ui` sits on `core/*`, `devmode`, `i18n`, `release` and `ui/caps`; `core/*` imports only `core/*` and `release`. Every other package is a leaf: it imports nothing internal outside its tests.

| Package | Layer | What it does |
| :-- | :-- | :-- |
| `cmd/aval` | entry | Parses the command line and wires each command to its package. |
| `internal/core/manifest` | core | Reads `install.manifest`, the single source of what is installed and where. |
| `internal/core/plan` | core | Turns the manifest and a platform into the list of links to make. |
| `internal/core/platform` | core | Detects the OS, the shell and what the machine can do. |
| `internal/core/install` | core | Executes a plan; whatever it displaces goes to a backup first. |
| `internal/core/backup` | core | Records every move under `~/.aval-backup`, so any change can be undone. |
| `internal/core/bugreport` | core | Builds the redacted `aval bugreport` archive: an allow-list of members, anonymised paths, masked secrets, a final scan. |
| `internal/core/sync` | core | Keeps live agent settings (`~/.claude/settings.json`) aligned with the repo. |
| `internal/core/txsync` | core | Runs sync as a transaction: back up, apply, verify, undo on failure. |
| `internal/core/doctor` | core | Audits the machine against the repo: links, settings, hooks, tools. |
| `internal/core/deps` | core | The external tool inventory (`deps.manifest`, embedded) and its offline, parallel probes. |
| `internal/core/uninstall` | core | Removes aval's links and puts back what they displaced. |
| `internal/core/update` | core | Refreshes an installation: pull, then re-apply. |
| `internal/core/config` | core | Owns the aval config file (`key = value`). |
| `internal/core/repoloc` | core | Finds the aval repository on disk. |
| `internal/core/agentcfg` | core | The single configuration model (rules, skills, commands, agents, hooks, permissions, MCP) and the Adapter interface each agent runtime implements. |
| `internal/core/agentcfg/contract` | core | The contract suite every adapter passes: deterministic, projected or reported, confined to its target, idempotent. |
| `internal/core/agentcfg/fake` | core | The reference adapter the contract is proven against. |
| `internal/core/agentcfg/claude` | core | The Claude Code adapter: renders ~/.claude/settings.json (hooks, permissions, Windows exec form) and merges it into the live file with the personal keys and the private overlay; `aval sync` goes through it. |
| `internal/core/agentcfg/codex` | core | The Codex adapter: renders a Codex home (AGENTS.md, config.toml with the MCP servers, hooks.json, role files, skills) and reports what Codex cannot express. |
| `internal/core/agentcfg/gemini` | core | The Gemini CLI adapter: renders a Gemini home (GEMINI.md, settings.json with MCP and hooks, TOML commands, skills) and reports what Gemini cannot express. |
| `internal/core/agentcfg/opencode` | core | The OpenCode adapter: renders opencode.json from the repo's native config plus the model's MCP servers, with AGENTS.md, commands, agents and skills. Unverified against the CLI. |
| `internal/core/agentcfg/pi` | core | The Pi coding agent adapter: renders an isolated Pi agent directory (AGENTS.md with the shared rules, settings, mcp.json, skills, prompts), reports what Pi cannot express, and refuses any API key. |
| `internal/core/generation` | core | Immutable, content-addressed generations: every adapter's rendering stored read-only under ~/.aval/generations/<id>/ (id gen-<16 hex> of the content hash), listed and diffed. |
| `internal/core/secrets` | core | Keeps tokens in the OS keychain behind a Store port; values are never printed. |
| `internal/core/model` | core | The aval core model: workspaces, tabs, panes and terminals, a pure layout tree, and its snapshot and journal on disk. |
| `internal/core/api` | core | The aval core protocol (JSON lines) and its unix socket server: single-instance lock, private socket, peer check, handshake, the model behind it. |
| `internal/core/genui` | core | The generative UI tool as an MCP server over stdio: five panel kinds with their schemas, shown through the core socket, the person's answer returned. |
| `internal/core/agentstate` | core | The agent states of aval core: the transition of each OSC 7501 report, the urgency order of the agent list (blocked first), `notify.toml` and the dispatcher that notifies on `blocked` or `done` through the `run.Notifier` port. |
| `internal/core/run` | core | `aval run --task`: the task-file parser, the persisted run records, and the run that starts an agent in a task's worktree and notifies once when it is done or blocked. |
| `internal/core/worktree` | core | The per-task git worktree of aval core (port of the zsh `wt`): `.worktrees/<name>` on its own branch, the ignored `.env` files and a port no other task of the repo uses. |
| `internal/core/client` | core | Dials the aval core socket, shakes hands with the protocol version and calls its methods. |
| `internal/ui` | ui | The hub: themes, screens, the preview, confirm, run, result rhythm. |
| `internal/ui/caps` | leaf | Detects what the terminal can render, from the environment only. |
| `internal/ui/cli` | ui | Status glyphs and words for plain command output. |
| `internal/i18n` | leaf | The message catalog, English and Spanish, with plurals. |
| `internal/release` | leaf | Versions, preflight checks and notes from git history. |
| `internal/relay` | leaf | The context relay core: when to relay and what the new context holds, with no I/O. |
| `internal/relay/adapter/claudehook` | relay adapter | Capsule facts from a Claude Code transcript for the classic PreCompact and SessionStart hooks (fallback ladder level 2). |
| `internal/relay/adapter/claudemod` | relay adapter | Turns what the Claude Code relay mod sends into a relay request. |
| `internal/relay/adapter/facts` | relay adapter | Repository facts for the capsule from file reads, without a git process. |
| `internal/relay/adapter/statefs` | relay adapter | The relay's journal, session locks and status line summary on disk, written atomically with mode 0600. |
| `internal/relay/adapter/workfacts` | relay adapter | Open plan tasks and the git working tree for the capsule; git runs with a short timeout and a failure omits the section. |
| `internal/relay/adapter/jobs` | relay adapter | Durable jobs (`aval job`): a detached supervisor runs the command, keeps its log and exit code, and per-chain cursors give each chat only the output it has not read. |
| `internal/relay/adapter/rulesgen` | relay adapter | The relay rules block of each runtime, rendered from `config/shared/relay-rules.tmpl` and sized by tier, between markers in its rules file; `aval rules sync --check` covers it. |
| `internal/relay/adapter/transcript` | relay adapter | Reads a runtime's session transcript from a byte offset into the requests and token counts the capsule and the estimator use; a half-written last line is left for the next read. |
| `internal/relay/simulate` | relay adapter | The relay replay simulator: replays recorded sessions against relay policies with a cache model and prices each one, calling the real `Decide`; it does no I/O and is loaded only by `aval relay simulate`. |
| `internal/relay/runtime/hookdialect` | relay runtime | Per runtime, the hook events, input keys, output shape and capability vector that `aval hook relay <runtime> <event>` speaks; a runtime whose spike has not passed is held at the floor tier. |
| `internal/relay/adapter/mcpserver` | relay adapter | The stdio MCP server of the relay floor (`aval relay mcp`): relay tools, resources and the continue prompt, hand-rolled, tier T3 on any runtime that loads it. |
| `internal/relay/adapter/acp` | relay adapter | The Agent Client Protocol side of the relay (T2): drives an agent headlessly (`aval relay run`): tracks its `session/update` stream for usage, edited files and last messages, and relays into a new session at the threshold. |
| `internal/relay/adapter/appserver` | relay adapter | The Codex app-server client: injects the capsule into a thread as Responses API items, asks Codex to compact it and reads its token usage. |
| `internal/relay/adapter/jsonrpc` | relay adapter | The newline-delimited JSON-RPC transport the ACP and Codex app-server clients share: id correlation, requests answered off the read loop, notifications in order. |
| `internal/relay/adapter/notify` | relay adapter | The OS notification of a relay as an argv: osascript, notify-send, a PowerShell toast on Windows and WSL, or an OSC 9 sequence; the text is never part of a script. |
| `internal/relay/runtime` | relay adapter | The profiles of Pi, OpenCode, Kilo Code, Hermes and OpenClaw: the documented capability vector, the spike result that gates it, and slot conflicts (#68). |
| `internal/devmode` | leaf | The `aval dev` sandbox: a throwaway HOME for trying aval. |
| `internal/devmode/check` | leaf | The step table and runner behind `aval dev check`: what CI runs, locally. |
| `internal/deck` | leaf | Renders a JSON slide spec into a PDF deck. |
| `internal/diffreview` | leaf | Reads the uncommitted diff, keeps line review comments and composes the message sent to an agent; used by the core review methods. |
| `internal/lint` | leaf | The rules and runner behind `aval lint`: skills, links, hooks, MCP files and agent rules, offline. |
| `internal/eval` | leaf | The scenarios, runner seam and report behind `aval eval`: scripted agent actions replayed against the real hooks, offline. |
| `internal/agent/budget` | leaf | Measures always-on context and hook latency per agent. |
| `internal/agent/skills` | leaf | Discovers skills by scope with their cost and recent use; creates, moves and switches them. |
| `internal/agent/mcp` | leaf | Lists MCP servers by scope, probes their always-on cost, counts their use and switches them on or off. |
| `internal/agent/fmthook` | leaf | Hook that formats the file an agent just edited with its project's formatter. |
| `internal/agent/lessons` | leaf | Hook that injects a short lesson when a tool call matches it. |
| `internal/agent/prepush` | leaf | The git pre-push gate against employer material and secrets. |
| `internal/agent/guard` | leaf | Hook that denies destructive Bash commands in bypass mode, with a private allow-list. |
| `internal/agent/donegate` | leaf | Stop gate: runs the typecheck and tests of what changed in the turn and blocks once with the failures. |
| `internal/agent/hookprofile` | leaf | Which hooks run under `AVAL_HOOK_PROFILE` (minimal, standard, strict); the guard is always on. |
| `internal/agent/rateguard` | leaf | Hook that stops bursts of requests to hosts that ban rapid clients. |
| `internal/agent/notes` | leaf | The per-repo notes file `.aval/notes.md`: parse, prune and render. |
| `internal/agent/memory` | leaf | The `aval memory` port: Store, in-memory and Engram adapters, versioned JSONL, idempotent import. |
| `internal/agent/repoprofile` | leaf | SessionStart hook that tells the agent the project's stack. |
| `internal/agent/review` | leaf | Sizes a code review from git: a risk tier and the lenses to run. |
| `internal/agent/contextport` | leaf | The ports of the context tools: OutputFilter (RTK) and CodeGraph (code-review-graph), with passthrough adapters and contract suites. |
| `internal/agent/rtkhook` | leaf | Hook that rewrites Bash commands through `rtk`. |
| `internal/agent/rules` | leaf | Mirrors the blocking rules of CLAUDE.md into OpenCode's AGENTS.md. |
| `internal/agent/statusline` | leaf | Renders Claude Code's status line. |
| `internal/agent/transcript` | leaf | Streams Claude Code transcripts as normalized events with bounded memory; the reader insights and later history search share. |
| `internal/agent/insights` | imports `transcript` | Folds transcript events into content-free aggregates: complaints, tool errors, denials, skills, compactions, interruptions. |
| `internal/agent/history` | imports `transcript` | Fuzzy search over past sessions of every project: a local incremental index by modification time and the command that resumes a hit. |
| `internal/agent/usage` | leaf | Reads Claude Code and Pi transcripts into tokens, cost and the 5 h and 7 d windows (`aval usage`). |
| `internal/design/shot` | leaf | Renders a page in an installed Chromium browser over DevTools and audits the layout. |
| `internal/devops/dockerclean` | leaf | Reclaims Docker space on Kiri, never touching volumes. |
| `internal/devops/heavy` | leaf | Runs heavy jobs one at a time and ends the largest build or test tree when memory runs low. |
| `internal/devops/kiri` | leaf | Makes Docker ready on Kiri, idempotently. |
| `internal/devops/reaper` | leaf | Ends orphaned test processes. |
| `internal/docs/pdfreport` | leaf | Scaffolds a print-grade A4 PDF project. |
| `internal/term/macos` | leaf | macOS defaults and the screenshot LaunchAgent. |
| `internal/term/pty` | leaf | A PTY that outlives its client, its scrollback ring and the OSC 7501 parser. |
| `internal/term/tmux` | leaf | Helpers tmux, Ghostty, yazi and the prompt call. |
| `internal/term/tmux/e2e` | leaf | Real-tmux integration tests for those helpers. |
| `internal/appdirs` | leaf | Config, cache and state base directories per system (XDG, %APPDATA% for the config on Windows, dot folders). |
| `internal/testenv` | leaf | Cross-OS test helpers. |
| `tools/brand` | tool | Generates the README images; not part of the binary. |

## Data flow

The repository declares; the machine follows. Nothing is written without a backup, and the hub only reads.

```mermaid
flowchart LR
  MF["install.manifest"] --> M["core/manifest"]
  CF["config/ and skills/"] --> P
  M --> P["core/plan"]
  PF["core/platform"] --> P
  P --> I["core/install"]
  I --> B["core/backup"]
  ST["core/txsync and core/sync"] --> B
  I --> L["~/.claude, ~/.config, shell, terminal"]
  ST --> L
  D["core/doctor"] -.audits.-> L
  U["core/uninstall"] -.reads.-> B
```

1. `core/manifest` reads `install.manifest`; `core/plan` combines it with `core/platform` into links.
2. `core/install` makes the links after moving anything in the way into `core/backup`.
3. `core/txsync` keeps the live settings in line, in a transaction that `core/doctor` verifies.
4. `core/uninstall` and `aval restore` read the backup to put the machine back.

## Where a change goes

| I want to… | Where | Reference test |
| :-- | :-- | :-- |
| Add a command | `cmd/aval` (dispatch in `main.go`), logic in its domain package | `tests/cli_smoke_test.go` |
| Add a hook | `internal/agent/<name>`, wired in `cmd/aval/agent_hook.go` and `config/claude/settings.json` | `cmd/aval/agent_hook_test.go` |
| Change what is installed | `install.manifest`, never a hard-coded path | `tests/manifest_test.go` |
| Change how settings sync | `internal/core/sync`, `internal/core/txsync` | `internal/core/sync` tests |
| Add user-facing text | `internal/i18n` catalogs, both languages | `internal/i18n/catalog_test.go` |
| Add a shared skill | `skills/`, fanned out by the manifest | `tests/distributed_skills_test.go` |
| Add a package or an import | The layers above; a new edge needs an ADR | `tests/architecture_test.go` |
| Add a dependency | A row in [docs/dependencies.md](docs/dependencies.md) | `tests/dependencies_test.go` |
| Grow a file or a function | Limits: 500 lines per file, 60 per function, complexity 15; the exceptions in `tests/testdata/quality-allowlist.txt` only shrink | `tests/quality_test.go` |
| Change CI | `.github/workflows/ci.yml` | `tests/workflows_test.go` |
| Cut a release | `aval release`, see [docs/releasing.md](docs/releasing.md) | `internal/release` tests |
