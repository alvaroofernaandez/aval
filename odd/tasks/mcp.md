# mcp: `aval mcp` lists MCP servers, what they cost, and switches them off

Issue: #42 (v0.3.0 · 12). Closes #42. Reuses the executable lookup of `aval deps`.

## Behaviour

- `internal/agent/mcp` reads four sources: `~/.claude.json` user servers, its per-project local
  servers, each project's `.mcp.json`, and the claude.ai connectors listed in `claudeAiMcpEverConnected`.
  A server carries scope, project, transport and state. Env and header values are never printed.
- `aval mcp [--json]` lists them with the cached cost; no probe, under 200 ms.
- `aval mcp --probe` starts each stdio server (or posts to the HTTP endpoint) with a 5 s timeout, 4 at a
  time, sends `initialize` and `tools/list`, and estimates tokens as bytes/4. The estimate is cached in
  `~/.cache/aval/mcp-cost.json` keyed by the definition hash. A silent server is `no data`.
- Real use: `mcp__<server>__*` calls in the transcripts of the last 30 days.
- `aval mcp off|on NAME [--project DIR]` edits only the enablement list (`disabledMcpServers` or
  `disabledMcpjsonServers`) with a backup and an atomic write; repeating it changes nothing.
- `aval mcp --recommend`: servers with a high cost and no calls in 30 days, by tokens saved.
- The output says tokens are an estimate (bytes/4).

## Tasks

- [x] **M1 reader**: the four sources from fixtures, no secrets in any printable form.
- [x] **M2 probe**: stdio and HTTP `initialize` plus `tools/list`, timeout, parallel cap, the cost cache.
- [x] **M3 usage**: count `mcp__<server>__` calls in the transcripts.
- [x] **M4 switch**: `off` and `on`, backup, atomic write, idempotent.
- [x] **M5 recommend**: sort by tokens saved, skip servers with recent use.
- [x] **M6 command**: `aval mcp`, usage text, i18n, docs.

## Not in scope

A full MCP client, installing or updating servers, the provider's tokenizer.
