# ACP conversation profile

What a client such as aval desktop can rely on when it drives an agent
conversation through `aval acp -- <agent command...>`. The proxy speaks the
[Agent Client Protocol](https://agentclientprotocol.com) on its stdin and
stdout, starts the agent as a child, and forwards every message both ways.

Each row says how it is known:

- **tested**: aval's own behaviour, pinned by a test named in the row.
- **observed**: seen from a real agent, with the agent and version.
- **hypothesis**: from the ACP schema or an agent's docs, not seen yet.

No real agent has run a full turn through the proxy yet (#418): `gemini --acp`
0.34.0 is the only one installed where this was written, and it answers
`initialize` but refuses `session/new` without credentials. The turn the tests
replay, `internal/relay/adapter/acp/testdata/synthetic-turn.jsonl`, is
hand-written.

## What the proxy guarantees

| Guarantee | Status |
| --- | --- |
| Every method and notification is forwarded both ways; only a `sessionId` member at the top level of `params` is rewritten | tested: `TestProxy_Replay` |
| Forwarded `params` keep their bytes, `_meta` and unknown members included, except that whitespace is removed and top-level keys come out sorted | tested: `TestProxy_Replay`, `TestConn_KeepsHTMLCharacters` |
| The client keeps the `sessionId` of its first `session/new` for as long as the proxy runs, across relays | tested: `TestProxy_StableClientSessionID` |
| A relay happens only between two turns, never during one | tested: `TestProxy_StableClientSessionID` |
| After a relay the client gets one `_aval/relay` notification (below), sent before the turn is forwarded to the new session | tested: `TestProxy_NoticesTheRelay` (once, with the client's id) |
| `session/request_permission` reaches the client while a turn runs, and the client's answer reaches the agent unchanged | tested: `TestProxy_ForwardsPermissionRequests` |
| The agent process ends when the client closes stdin (killed after 5 s if it does not) | tested: `TestAcp_NoAgentLeftAfterStdinCloses` |

### `_aval/relay`

```json
{"jsonrpc": "2.0", "method": "_aval/relay",
 "params": {"sessionId": "<client id>", "from": "<old agent session>", "to": "<new agent session>", "tokens": 84000}}
```

ACP reserves method names that start with `_` for extensions; a client that does
not know it can ignore it. `tokens` is the context the old session had reached.

## Client to agent

| Method | Shape the desktop relies on | Status |
| --- | --- | --- |
| `initialize` | answer: `protocolVersion` 1, `agentCapabilities` (`loadSession`, `promptCapabilities`), `authMethods`, `agentInfo` | observed: gemini-cli 0.34.0 (`loadSession: true`; four `authMethods`, two with `_meta`) |
| `session/new` | `{cwd, mcpServers}`; answer `{sessionId}`; an agent without credentials answers error `-32000` | observed: gemini-cli 0.34.0 (the error) |
| `session/load` | only when `loadSession` is true | hypothesis |
| `session/prompt` | `{sessionId, prompt: [content blocks]}`; answer `{stopReason}`: `end_turn`, `max_tokens`, `max_turn_requests`, `refusal`, `cancelled` | hypothesis |
| `session/cancel` | notification `{sessionId}`; the turn then ends with `stopReason: cancelled` | hypothesis |

## Agent to client

### `session/update`

`params`: `{sessionId, update: {sessionUpdate: <kind>, ...}}`.

| Kind | Members | Status |
| --- | --- | --- |
| `user_message_chunk`, `agent_message_chunk`, `agent_thought_chunk` | `content` (a content block, usually `{type: text, text}`) | hypothesis |
| `tool_call` | `toolCallId`, `title`, `kind` (`read`, `edit`, `delete`, `move`, `search`, `execute`, `think`, `fetch`, `other`), `status` (`pending`, `in_progress`, `completed`, `failed`), `content`, `locations` (`[{path, line?}]`) | hypothesis |
| `tool_call_update` | `toolCallId` and only the members that changed | hypothesis |
| `plan` | `entries: [{content, priority, status}]`, the whole plan each time | hypothesis |
| `usage_update` | `used`, `size` (tokens) | hypothesis; the proxy reads it to decide a relay |

### `session/request_permission`

A request, answered by the client.

| Part | Shape | Status |
| --- | --- | --- |
| params | `{sessionId, toolCall: {toolCallId, ...}, options: [{optionId, name, kind}]}` | hypothesis |
| `kind` | `allow_once`, `allow_always`, `reject_once`, `reject_always` | hypothesis |
| answer | `{outcome: {outcome: "selected", optionId}}`, or `{outcome: {outcome: "cancelled"}}` when the turn was cancelled | hypothesis |

## Helpers nested under a tool call

Base ACP has no member that names a parent tool call. Until a real capture
shows what each agent sends, the desktop's rule is:

| Agent | Rule | Status |
| --- | --- | --- |
| Claude Code, through an ACP adapter | a `tool_call` whose `_meta.claudeCode.parentToolUseId` names another `toolCallId` is nested under it | hypothesis |
| Gemini CLI, opencode | none known: every tool call is top level | hypothesis |
| Any | the `subagent_update` proposal in the ACP repository's subagents RFD | hypothesis: a proposal, not in the schema |

The proxy never drops or changes `_meta` or a member it does not know
(`TestProxy_Replay`), so the rule can change without a change to aval.

## Not covered

- Codex: it speaks the app-server protocol, not ACP (ADR 0017).
- The aval core socket: the agent `aval acp` starts is not a core terminal.
  That protocol is [core-protocol.md](core-protocol.md).
