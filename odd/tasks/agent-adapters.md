# agent-adapters: OpenCode, Codex and Gemini on the single model, plus the support matrix

Issue: #10 (v0.6.0 · 03). Closes #10. Builds on #9 (the Claude Code adapter) and #127 (Pi).

Why: with one adapter the single model proves nothing, and a user who switches
runtime must know what they lose (hooks, permissions, subagents). The matrix is
generated from the adapters, so it cannot drift from what they do.

## Behaviour

- **Packages.** `internal/core/agentcfg/{opencode,codex,gemini}`, each an
  `agentcfg.Adapter` rendering a whole config directory, like Pi. They import
  only `agentcfg` (ADR 0002: `core/*`). `txsync.Adapters` lists them, so every
  generation renders them. Nothing here writes a real `~/.codex`, `~/.gemini` or
  `~/.config/opencode`; `aval sync` is unchanged and still targets Claude Code.
- **Codex** (a `CODEX_HOME`): `AGENTS.md`, `skills/`, `config.toml`
  (`[mcp_servers.*]`), `hooks.json`, `agents/<n>.toml`. Commands: partial, a
  command becomes a skill (`$name`) because Codex removed custom prompts.
  Permissions: unsupported, warned.
- **Gemini** (a `~/.gemini`): `GEMINI.md`, `skills/`, `commands/<n>.toml`,
  `agents/<n>.md`, `settings.json` (`mcpServers`, `mcp.excluded`, `hooks`).
  Hook events and tool names are translated, timeouts go to ms. Agents are
  inert until `experimental.enableAgents` (aval does not set it: subagents then
  run in YOLO mode). Permissions: unsupported, warned.
- **OpenCode** (`~/.config/opencode`): `AGENTS.md`, `skills/`, `commands/`,
  `agents/`, `opencode.json` = `Native["opencode"]` (read by `Load` from
  `config/opencode/opencode.json`) plus the model's MCP servers. Hooks (TS
  plugins) and permissions: unsupported, warned. **Unverified**: OpenCode is not
  installed here.
- **Matrix.** `agentcfg.Matrix(adapters)` builds feature-by-runtime rows from
  `Capabilities()` and the optional `Documented` interface (notes, what the
  adapter was checked against). `aval agents matrix [--json]` prints it;
  `docs/agents-matrix.md` is generated and a test fails when it is stale.

## Verification (real CLIs, throwaway HOME)

- Codex 0.155.1: `codex mcp list` reads the rendered `config.toml`.
- Gemini 0.34.0: format read from the installed package (hook events, MCP
  keys, `mcp.excluded`, skills and agents dirs, command TOML).
- OpenCode: from the documented format only.

## Tests (RED first)

1. Per adapter: fixture with a skill, a command, an agent, a hook, an MCP
   server; the expected files exist (fails today: the adapter renders nothing).
2. `contract.Run` for each adapter (AC-1).
3. OpenCode parity golden: the repo's `opencode.json` renders unchanged (AC-2).
4. Every unsupported or lossy element warns (AC-6).
5. Matrix golden and `--json` stability; the docs file is current (AC-4, AC-5).
6. Budgets: render under 1 s, matrix under 200 ms.

## Not done

- `aval sync --runtime <x>`: sync has no `--runtime` flag; the budget is
  measured on `Render` and `aval agents matrix`. Needs an owner decision.
- Translating permissions into Codex exec rules, Gemini policies or OpenCode
  `permission`: unsupported for now, warned.
