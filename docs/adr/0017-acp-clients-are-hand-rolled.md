# 0017. The ACP and Codex app-server clients are hand-rolled

Status: accepted (2026-12-07)

## Context

Issue #70 gives the relay a programmatic route (T2) for runtimes that speak
the Agent Client Protocol, and a client for the Codex app-server. Issue #58
asked whether to hand-roll those clients or adopt an SDK. The relay needs a
small part of each protocol: `initialize`, `session/new`, `session/prompt`,
`session/cancel`, `session/close`, the `session/update` stream and
`session/request_permission` on ACP; `initialize`, `thread/start`,
`thread/inject_items`, `thread/compact/start` and `thread/tokenUsage/updated`
on the app-server. The proxy must also forward every other method it does not
know, with only the session id rewritten.

## Decision

Hand-roll both over one transport, `internal/relay/adapter/jsonrpc`
(newline-delimited JSON-RPC, id correlation, requests answered off the read
loop, notifications in order, an `OmitVersion` option because the Codex
app-server leaves out the `jsonrpc` member). `go.mod` gains no dependency.

Two packages sit on it: `internal/relay/adapter/acp` (driver, proxy, usage
tracker) and `internal/relay/adapter/appserver`. The layering rule of ADR 0002
gets a dated amendment so each may import the transport.

The Codex field names were read from `codex app-server generate-json-schema`
(codex-cli 0.155.1): `thread/inject_items` takes `threadId` and raw Responses
API `items`; `thread/compact/start` takes `threadId`;
`thread/tokenUsage/updated` carries `tokenUsage.total.totalTokens` and
`tokenUsage.modelContextWindow`.

## Rejected alternatives

- An ACP SDK. A proxy has to pass through methods it does not model; a typed
  SDK drops or rejects unknown ones, and it would add a dependency to
  maintain for about 300 lines of framing and mapping.
- Raw `os/exec` with line splitting in each client. Two copies of the id
  correlation and of the read-loop rules (the answer that arrives just before
  the stream ends) is where the bugs were found while writing the transport.

## Consequences

- No new dependency; the transport is covered by its own tests, 8 of them,
  run with `-race`.
- The clients model only what the relay uses. A protocol change in an unused
  method costs nothing; one in a used method fails a test against the fake.
- The proxy is unverified against a real editor: spike A1 is not run (Zed and
  opencode are not installed here), so `aval acp` ships marked unverified.
  Codex (spike C2) is not run either: the client is checked against a fake
  that follows the generated schema, not against `codex app-server`.
- Two things are for the owner to install and run before the proxy is called
  verified: Zed or another ACP editor, and an ACP agent (`opencode acp` or
  `gemini --acp`).
