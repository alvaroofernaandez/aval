# secrets-followup: header and flag secrets, guard rule, real stores, budgets

Issue: #138 (v0.3.1 · 02). Closes #138. Follow-up of #41 (`odd/tasks/secrets.md`).

Why: `doctor --security --fix` moves only `env` values of stdio servers into the
keychain; inline values in `headers` and in flag arguments stay in plaintext. An
agent in bypass mode can still read the keychain through Bash. Only the macOS
adapter was run against a real store, and no budget is measured.

## Behaviour

- **Headers** (http/sse servers in Claude Code files): each inline header value
  goes to the keychain and the entry gets
  `"headersHelper": "aval secrets headers Header=NAME[,Header2=NAME2]"`; the header
  leaves `headers`. The mappings live in the helper command (same syntax as
  `exec`), so no extra state is needed. `aval secrets headers Header=NAME,...`
  prints `{"Header":"value"}` from the keychain. `Authorization` and
  `Proxy-Authorization` count as secret headers. A server whose `headersHelper`
  is not an aval one is left alone.
  Not `${VAR}`: Claude Code reads credential-named variables as empty in remote
  `headers` (docs: mcp, "Environment variable expansion"). Other clients:
  reported, not rewritten.
- **Flag arguments** (`--token=V`, `--token V`, `--api-key ...` in stdio `args`):
  the value goes to the keychain and the argument becomes a placeholder that
  `aval secrets exec` replaces in the child argv: `{{secret:NAME}}`. `exec` accepts no mapping list
  (`exec -- cmd`); an unknown NAME is an error, never an empty substitution.
- **Guard**: rule `secret-read` also denies `security find-generic-password` /
  `find-internet-password` with `-w` or `-g`, and `secret-tool lookup`, through
  the existing unwrap (sh -c, env, sudo, ...).
- **Real stores**: CI runs the `integration` tag on ubuntu (gnome-keyring under
  `dbus-run-session`) and windows (Credential Manager); macOS stays local.
- **Budgets**: benchmarks for `secrets get`/`exec` (memory adapter, < 50 ms) and
  `doctor --security --fix` on 10 servers (< 1 s), guarded in `tests/`; real
  keychain latency measured and written in the guide.
- **`security -i`**: an integration test pins the exit status of a failed
  `add-generic-password`; the adapter checks it.

## Tasks

- [x] **F1 guard**: rule + corpus cases (RED: `security find-generic-password -w -s x` allowed today).
- [x] **F2 `security -i` exit status**: verified 2026-12-02, it exits with the failed command status (44 not found, 45 duplicate); pinned by an integration test, no adapter change.
- [x] **F3 headers**: `aval secrets headers`, migration of `headers` to `headersHelper`, idempotent, redacted backup.
- [x] **F4 flag args**: detection shared with the check, rewrite, placeholder expansion in `exec`.
- [ ] **F5 real stores in CI**: ubuntu and windows integration jobs.
- [ ] **F6 budgets**: benchmarks, budget guard, latency in the guide.
- [ ] **F7 docs**: guide, ADR amendment (headers and flags are now rewritten), CHANGELOG.

PRs: F1+F2 · F3+F4 · F5+F6+F7, chained.

## Decisions taken

- Owner (2026-12-02, Q1): flag secrets use the aval-only placeholder
  `{{secret:NAME}}`; `${NAME}` was rejected because Claude Code expands it first
  and warns when it is unset.
- Headers use `headersHelper`, not `${VAR}` (credential names expand to empty).

## Out of scope

- Rewriting headers for clients other than Claude Code.
- A plaintext fallback when no keychain exists.
