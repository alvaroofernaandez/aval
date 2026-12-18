# ACP conversation profile (#418)

aval-desktop drives an agent conversation by speaking ACP to
`aval acp -- <agent>`. This plan writes that contract down and makes the proxy
keep it.

Two chained PRs: `feat/acp-conversation-01` > `-02`.
Worktree `.claude/worktrees/acp`.

## Decision (owner, 2026-12-18)

Code first, real spike later. `gemini --acp` (0.34.0) is the only ACP agent
installed and refuses `session/new` with "Gemini API key is missing or not
configured"; opencode and a Claude Code ACP adapter are not installed. The
fixtures are hand-written and say so; every doc row is `hypothesis` except the
`initialize` answer of gemini, which was observed. The real spike A1 goes to a
follow-up issue for the owner.

## Design

- `_aval/relay` notification to the client after a swap:
  `{"sessionId": <client id>, "from": <old agent session>, "to": <new>, "tokens": n}`,
  sent once per swap, before the forwarded `session/prompt`.
- `rewrite` re-marshals the params map: nested members (`_meta` included) stay
  byte-equal, top-level key order may change. The Replay test compares each
  line as JSON with `sessionId` mapped, not as bytes.
- Fixtures `internal/relay/adapter/acp/testdata/*.jsonl`: one agent-to-client
  line per row, covering every update kind of the issue, a permission request
  and a `tool_call` with `_meta` naming a parent tool call.
- Lifetime: `runAcp` stops the agent when stdin closes; a test with a real child
  process checks none is left.

## Tasks

- [x] **T1** (PR 1) `_aval/relay` notice + test (forced relay, sent once, id kept)
- [x] **T2** (PR 1) Replay fixtures through `NewProxy`, `_meta` passes through
- [x] **T3** (PR 1) `go test ./cmd/aval -run Acp`: no agent child after stdin closes
- [x] **T4** (PR 2) `docs/acp-conversation.md`, links from `docs/guide.md` (cli.md is generated) and
  `docs/core-protocol.md`, ADR 0017 dated amendment
- [x] **T5** follow-up issue #471: real spike A1 (owner authenticates an agent)

## Out of scope

The desktop's conversation view, Codex, registering the agent on the core
socket, multiplexing sessions.
