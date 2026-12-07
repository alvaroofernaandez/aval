# core-conformance: a protocol conformance suite for non-Go clients

Issue: #219 (v0.5.0 · 10). Closes #219. Builds on #13 (the versioned protocol).

Why: ADR 0008 puts the conformance suite in aval, and ADR 0011 says the first client
is Rust (aval-desktop). A client is correct when it passes the suite, not when it
shares Go code.

## Behaviour

- **Shape.** The suite plays the core: `aval ctl conformance --protocol 1 -- <client...>`
  listens on a temporary unix socket and, for each recorded case, starts the client
  command, plays the scripted lines, and compares what the client printed. Nothing
  assumes Go: the cases are JSON files, the client is any program.
- **Case file** (`internal/core/api/conformance/v1/*.json`, embedded): `client` (what
  the client does after it connects), `script` (`recv` a request pattern, `send` a
  line, `close`), `expect` (the lines the client prints).
- **Client contract.** Env `AVAL_CONFORMANCE_SOCKET`, `_CASE_FILE`, `_PROTOCOL`. The
  client connects with its normal handshake and prints one JSON line for the connect
  and one per action.
- **Cases (protocol 1, only what is on main).** hello first and its result, version
  refused, peer refused (id 0), request ids distinct and echoed, error shape, events
  in order per terminal.
- **Pinned version.** `--protocol` is required; an unknown version is an error.
- **Tests.** RED: a double that skips the handshake version check fails the named
  case `handshake-version-refused`. GREEN: the Go client passes every case.
- **Docs.** `docs/core-protocol.md` gets a Conformance section with the command.

## Out of scope

- The Rust client. Methods of #215, #216, #218: cases land with them.
