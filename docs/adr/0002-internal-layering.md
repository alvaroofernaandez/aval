# 0002. Layering of `internal/`

Status: accepted (2026-11-23)

## Context

`internal/` holds leaf packages (`agent/*`, `devops/*`, `term/*`, `deck`,
`design/*`, `release`, `docs/*`, `devmode`), `core/*` (`backup`, `config`,
`doctor`, `install`, `manifest`, `plan`, `platform`, `repoloc`, `sync`,
`txsync`, `uninstall`, `update`), the `ui` package with `ui/caps` and `ui/cli`,
and `cmd/aval` on top. The Go compiler rejects import cycles but not a leaf
importing the UI or core importing a screen. Without a rule the graph drifts.

## Decision

Imports among internal packages follow these edges only:

- Leaves import nothing internal.
- `core/*` imports only `core/*` and `release`.
- `ui` imports only `core/*`, `devmode`, `release` and `ui/caps`.
- `ui/cli` imports only `ui` and `ui/caps`.
- Nothing imports `cmd/aval`.
- `internal/testenv` appears only in test imports.

`tests/architecture_test.go` checks every edge against a declared allowlist,
and `docs/architecture/` holds the generated model. Exceptions are counted and
may shrink, never grow. Changing the layering requires an amendment to this
ADR first, then the allowlist.

## Rejected alternatives

- **No rule, rely on review.** Reviewers miss edges; the compiler does not
  catch layering.
- **archsieve as the gate.** In Go it only sees import cycles (see 0001).

## Consequences

- A forbidden import fails `go test ./tests/`, reported as `file -> import`.
- Moving a package between layers is an ADR amendment, not a refactor detail.

## Amendments

### 2026-11-23

The decision above lists `design/*` among the leaves and does not name every
package. The allowlist that runs, `archRules` in `tests/architecture_test.go`,
is the precise rule:

- `design/hook` may import `design/ack`: the PreToolUse gate reads the ack it
  checks. `design/ack` and `design/gate` stay leaves.
- `ui` may import `design/gate` from test files only.
- `herdr/*` and `tools/*` are leaves.
- `ui/caps` is a leaf.

`docs/architecture/model.md` is generated from that table.

### 2026-11-23

`internal/i18n` is a new leaf (ADR 0006): it holds the message catalog and
the language selection, and imports nothing internal. Who may import it:

- `cmd/aval`, already allowed everything: it resolves the language and
  renders the config warnings that need it.
- `ui`, which carries the resolved language in `Options` and its frame for
  the TUI strings (task I2 of `odd/tasks/i18n.md`).
- `ui/cli`, whose `Printer` carries the language for the human CLI output
  (task I3).

`core/*` may not import it. Core returns data and typed errors
(`config.InvalidValueError`, `config.Warning`), and the front ends turn them
into text. The language is itself a config key, so `config.Load` reports a bad
value before any language is known; only the caller can render that warning in
the language that wins. Core results also feed `--json`, which stays English.

### 2026-11-24

`internal/relay` is a new leaf: the I/O-free core of the context relay
(issue #64, plan `odd/tasks/relay.md`). It imports nothing internal. Its
adapters live below it, in `internal/relay/*`, and may import
`internal/relay` only. `cmd/aval` wires them.

`core/*`, `ui` and `agent/*` do not import relay: the hooks and the status
line reach it only through `cmd/aval`, and the relay redacts credentials with
its own table instead of importing `agent/prepush`, whose table holds
employer names, not credential shapes.

### 2026-11-28

`internal/devmode/*` is a new family of leaves: the first member is
`internal/devmode/check`, the step table and runner behind `aval dev check`
(issue #55, task T8 of `odd/tasks/ecosystem-phase-3.md`). It imports nothing
internal and nothing imports it but `cmd/aval`, which wires it to the command
line. `internal/devmode` itself stays a leaf with no members of its own to
share: the sandbox and the check do not import each other.

The family is a rule of its own because `archRules` matches `internal/devmode`
exactly; a subpackage would otherwise be a package no rule matches.

### 2026-12-02

`internal/design/ack`, `internal/design/hook` and `internal/design/gate` were
removed, with the `aval design ack|gate` commands and the `design-gate` and
`design-shot-stop` hooks. The owner retired the blocking design pipeline: it
cost every UI edit a ceremony, and the numbers it measured are covered by the
palette tests in `internal/ui`. The 2026-11-23 amendment lines about
`design/hook` importing `design/ack` and `ui` importing `design/gate` from
tests no longer apply; the contrast helper those tests used now lives in
`internal/ui` as a test-only file. `internal/design/shot` stays a leaf behind
`aval shot`. The allowlist in `archRules` and the generated model no longer
list the removed packages.

### 2026-12-07

`internal/lint` is a new leaf: the rules and runner behind `aval lint` (issue
#5), which replaced `npx agnix`. It imports nothing internal and only
`cmd/aval` imports it; the command names and hook names it checks settings
files against are passed in by `cmd/aval` as `lint.Options`, so the package
never reaches into the command table. It is a rule of its own because
`archRules` matches `internal/lint` exactly.

### 2026-12-07 (relay transport)

`internal/relay/adapter/jsonrpc` is the one transport the ACP client and the
Codex app-server client share (issue #70, plan `odd/tasks/relay-acp.md`).
`internal/relay/adapter/acp` and `internal/relay/adapter/appserver` may
import it, and nothing else besides `internal/relay`: two adapters must not each carry a copy of the framing and
the id correlation. `archRules` gets a rule of its own for `acp` ahead of the
`internal/relay/*` wildcard; the transport itself stays under that wildcard
and imports nothing internal.

### 2026-12-07 (diff review)

`internal/diffreview` is a new leaf: the diff parser, the review comment store
and the message composer behind the review methods of aval core (issue #216,
plan `odd/tasks/core-diffreview.md`). It imports nothing internal. The methods
live in `internal/core/api`, so `internal/core/api` may import it, and only it
among the leaves: the parsing is a port of the herdr-app `diff-review` mod and
not core domain, and no other `core/*` package needs it. `archRules` gets a
rule of its own for `internal/core/api` ahead of the `internal/core/*`
wildcard, which keeps its rule for every other core package.

### 2026-12-08 (transcript reader)

`internal/agent/transcript` is the one reader of Claude Code session transcripts
(issue #28, plan `odd/tasks/v07-milestones.md`): a streaming JSONL scanner that
yields normalized events and imports nothing internal. `internal/agent/insights`
may import it, and nothing else: the extractors fold its events, and the later
readers (`aval history`, `aval insights --propose`) must read transcripts through
the same scanner instead of each carrying a copy of the line handling, the size
caps and the corrupt-line accounting. `archRules` gets a rule of its own for
`insights` ahead of the `internal/agent/*` wildcard; the reader stays under that
wildcard.

### 2026-12-08 (history search)

`internal/agent/history` (issue #30, `aval history`) may import
`internal/agent/transcript`, and nothing else: it indexes the reader's events
(first prompt, terms, directory, last activity) instead of carrying a second
JSONL reader. `archRules` gets a rule of its own for it ahead of the
`internal/agent/*` wildcard, like `insights`.

### 2026-12-08 (per-system directories)

`internal/appdirs` (issue #34, Windows support) is a leaf that resolves the
config, cache and state base directories per system: `%APPDATA%` and
`%LocalAppData%` on Windows, the XDG variables and dot folders elsewhere. Core
packages, agent hooks and `cmd/aval` all need the same rule, and each carried
its own copy with hand-built separators; any package may import it, the way any
test may import `internal/testenv`. `archRules` gets a rule for the package and
the checker treats an import of it as always allowed. It imports nothing
internal.

### 2026-12-08 (rule-compliance scenarios)

`internal/eval` (issue #37, `aval eval`) is a new leaf: the scenario types, the
`Runner` seam, the comparison of the decision a hook printed with the expected
one, and the report. It imports nothing internal. `cmd/aval` supplies the
runner that sends each payload through its own `run` seam, so the real hooks
run and the package never imports an agent package. `archRules` matches
`internal/eval` exactly.
