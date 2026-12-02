# 0010. Secrets live in the operating system keychain

Status: accepted (2026-11-28)

## Context

`aval doctor --security` only warned about an MCP server wired with a literal
token (`sec-mcp-inline-secrets`); the token stayed in plaintext JSON that ends
up in backups and issues (issue #41, plan `odd/tasks/secrets.md`).

## Decision

Tokens live in the operating system keychain, behind the `Store` port of
`internal/core/secrets`: macOS `security`, Linux `secret-tool`, Windows
Credential Manager, plus an in-memory adapter for tests. There is no plaintext
fallback: a machine without a keychain gets an error. `aval secrets` sets
(value from stdin, never an argument), gets, lists, removes and runs a command
with the secrets in its environment only. `aval doctor --security --fix` moves
the literal `env` tokens of stdio MCP servers into the keychain and rewrites the
entry to `aval secrets exec VAR=NAME -- <original command>`, after a redacted
backup and a store-and-read-back check. Headers and flag arguments were
reported, not rewritten, because there was no process to wrap.

## Rejected alternatives

- **An encrypted file or a plaintext fallback.** A second place for a token to
  leak, and a key to manage.
- **Third-party secret managers.** Out of scope; a dependency every user would
  need.

## Consequences

- A machine without a keychain cannot migrate a token; it is told so.
- The macOS adapter reads the value through a TTY prompt (`security -w`), a
  documented limitation.

## Amendments

### 2026-12-02

Headers and flag arguments are now rewritten (issue #138, plan
`odd/tasks/secrets-followup.md`). The decision above stands for `env`; it
extends as follows:

- An http/sse server with a literal header gets the value in the keychain, the
  header removed from `headers` and `"headersHelper": "aval secrets headers
  Header=NAME,..."` in its place. `aval secrets headers` prints the JSON object
  Claude Code reads, so the wrapped-process argument no longer applies: the
  helper is the process.
- The value of a secret flag (`--token=V`, `--token V`) goes to the keychain and
  the argument becomes `{{secret:NAME}}`, which `aval secrets exec` expands in
  the argv of the command it runs.

The real stores are exercised in CI under the `integration` build tag on Ubuntu
and Windows; macOS stays local only.
