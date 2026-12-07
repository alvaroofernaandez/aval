# Relay universal floor (#67): aval relay mcp, generated rules, aval job

Goal: every MCP-capable runtime gets at least tier T3 before any bespoke
adapter exists. Three runtime-independent pieces, built on the core of #64
(tiers, capsule, ledger, redaction, protocol); nothing of the core is copied.

Spec: issue #67. Host limits: spikes #63 and #65. Later builders: #68, #69, #70.

## Decisions

- D1. The server is hand-rolled stdio JSON-RPC (newline-delimited, MCP
  2025-06-18 subset: initialize, tools, resources, prompts, ping). No new
  dependency: AC-9 holds with an empty go.mod diff.
- D2. The command is `aval relay mcp`; `aval mcp` stays #42's.
- D3. One chain per working tree: the chain id is the hash of the repo root,
  `AVAL_RELAY_CHAIN` overrides it. MCP stdio carries no session id.
- D4. The context reading of a T3 runtime is the server's own traffic
  (`SourceHeuristic`, 50 % bound), or `context_tokens` when the model passes
  one. `due` is `Policy.Decide == ActionRelay` or an un-adopted handoff.
- D5. `aval relay resume` keeps meaning "unpause"; the paste-able prompt is
  `aval relay resume --print` (additive flag, no behaviour change without it).
- D6. Extension points for #68/#69/#70, no wider: `mcpserver.Options.Identify`
  (client name to runtime profile), `rulesgen.Runtimes` (table: runtime, rules
  path, tier), `relay.Generic` (unknown runtime). Nothing else is exported.
- D7. Jobs: `internal/relay/adapter/jobs`, detached with setsid (Unix) or a
  job object (Windows, build tags), logs and cursors under the state dir.
  The ledger of #64 reconciles them (`running`, `finished`, `lost`).

## Work units (chained PRs, 400 lines each at most)

- U1 handoff store + `relay.Generic` + mcpserver (relay tools, resources,
  prompt, due line) + `aval relay mcp` + `resume --print`.
- U2 jobs package + `aval job` + the five job tools in the server.
- U3 rulesgen + `config/shared/relay-rules.tmpl` + `aval rules sync` covers
  the blocks + docs.

## Tasks

- [ ] U1 RED TestMCP_ResumeAdoptsOnce, TestMCP_StatusCarriesDueLine
- [ ] U1 checkpoint redacts and persists; A5, A6 tests
- [ ] U1 generic profile TestGenericProfile_FallsToT4
- [ ] U1 `aval relay mcp`, `resume --print`
- [ ] U2 TestJob_SurvivesParentExit, TestAttach_CursorNoReplay
- [ ] U2 job tools
- [ ] U3 TestRules_BlockSizeByTier, TestRulesSync_CheckDetectsDrift (A10)
- [ ] Gates: gofmt, vet (+windows), go test ./..., Architecture
