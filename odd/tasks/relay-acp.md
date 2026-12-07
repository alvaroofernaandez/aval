# Relay over ACP: headless driver, proxy, Codex app-server (#70)

Goal: a programmatic new-session relay (T2) for runtimes reachable over the
Agent Client Protocol: `aval relay run -- <agent acp command>` drives a
headless chain loop, `aval acp -- <agent acp command>` is a proxy between an
ACP editor and the agent that swaps the session behind a stable client-facing
id. A Codex app-server client covers what ACP lacks.

Spec: issue #70. Built on the core and floor of #64 and #67 (policy, brakes,
capsule, chain, estimator, `aval relay mcp`, jobs). Nothing of those is copied.

## Decisions

- D1. Hand-rolled JSON-RPC, no SDK: the protocol subset is small (about ten
  methods), go.mod stays unchanged (dependency budget #58). Recorded in
  ADR 0017.
- D2. One shared transport, `internal/relay/adapter/jsonrpc` (newline
  delimited, id correlation, requests handled off the read loop). It has two
  users from day one: `adapter/acp` and `adapter/appserver`.
- D3. `<agent>` after `--` is the full ACP command, not a runtime name: no
  table of unverified per-runtime flags. The runtime name is the command's
  base name and keys the chain with the first session id (A14).
- D4. The turn boundary: the driver never starts `session/new` before the
  `session/prompt` of the old session has returned. Past the threshold
  mid-turn it sends `session/cancel` and waits for the answer, bounded by a
  timeout (A7). A headless task is one long prompt, so waiting for a natural
  end would never relay.
- D5. The swap closes the old session right after `session/new`, before the
  capsule prompt (that prompt blocks for the whole next turn).
- D6. Usage: `usage_update` is `SourceExact`; without it the stream chars
  feed `relay.Estimator.Transcript` (A11). The floor is the first reading of
  a session.
- D7. Permissions: the driver declares no fs or terminal capability. A
  permission request is rejected unless `--approve` (allow once) is given;
  the proxy forwards it untouched.
- D8. The proxy swaps at the next `session/prompt` after a turn ended over the
  threshold and puts the capsule in front of that prompt: no extra turn, the
  editor never sees it. Spike A1 is not run (no Zed, no opencode): the proxy
  ships marked unverified.
- D9. Codex: schema read from `codex app-server generate-json-schema`
  (codex-cli 0.155.1): `thread/inject_items` takes raw Responses API items,
  `thread/compact/start` takes a thread id, `thread/tokenUsage/updated`
  carries `tokenUsage.total.totalTokens` and `modelContextWindow`.

## Work units (chained PRs, as shipped)

- U1 plan and deck (#301).
- U2 `jsonrpc` transport (#302).
- U3 `acp` usage tracker (#310) and driver (#311).
- U4 `aval relay run` (#314).
- U5 proxy (#318) and `aval acp` (#319).
- U6 app-server client, ADR 0017, spike record, docs.

## Spikes

- A1 (proxy behind a real editor): not run, Zed and opencode are not installed. The proxy and `aval acp` ship unverified.
- C2 (Codex app-server against the real binary): not run; the schema was read with `codex app-server generate-json-schema` and the client is tested against a fake that follows it.
- Owner to install and run: Zed (or another ACP editor) and an ACP agent (`opencode acp` or `gemini --acp`); then point the editor at `aval acp -- <agent>`.

## Tasks

- [x] U1 TestConn_CallMatchesResponse, TestConn_RequestHandledWhileCallWaits
- [x] U3 TestTracker_*, TestDriver_RelaysAtThresholdWithNewSession
- [x] U3 TestDriver_NeverOverlapsTheOldTurn and TestDriver_AgentIgnoringCancelIsStuckAndNoNewSession (A7), TestDriver_NoUsageUpdate_UsesStreamEstimate (A11)
- [x] U3 TestDriver_ChainsAreKeyedByRuntime (A14), TestDriver_BrakeStopsASecondRelay
- [x] U4 `aval relay run`, `--approve`, usage
- [x] U5 TestProxy_StableClientSessionID, TestProxy_ForwardsPermissionRequests, BenchmarkProxy
- [x] U5 `aval acp`, usage and i18n
- [x] U6 TestAppServer_InjectItemsThenCompact
- [x] Gates: gofmt, vet (+windows), go test ./..., Architecture
