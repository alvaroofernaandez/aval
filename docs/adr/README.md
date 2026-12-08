# Architecture decision records

An ADR records one decision that shapes the codebase: the context it was made
in, what was decided, what was rejected and what follows from it. Read the
relevant ADR before changing the thing it governs.

## Template

Copy this into `NNNN-kebab-title.md`:

```markdown
# NNNN. Title

Status: proposed | accepted (YYYY-MM-DD) | superseded by NNNN

## Context

What forces the decision. Cite evidence: files, commits, issues.

## Decision

What aval does, in the present tense.

## Rejected alternatives

Each option and the reason it lost.

## Consequences

What gets easier, what gets harder, and how the decision is enforced.

## Amendments

Optional. Dated entries, newest last.

### YYYY-MM-DD

What changed and why.
```

## Rules

- **Never rewrite an accepted ADR.** If a decision changes, add a dated entry
  under `## Amendments` or write a new ADR that supersedes it and mark the old
  one `Status: superseded by NNNN`.
- Numbers are contiguous from 0001 and never reused. File names are
  `NNNN-kebab-case.md`.
- Every claim cites evidence from the repo, and is verified before it is written.
- Every ADR is listed in the index below.
- `tests/adr_test.go` enforces the sections, the `Status:` line, the numbering,
  the index and dated amendments.

## Index

| ADR | Status | Decision |
| --- | --- | --- |
| [0001](0001-go-only.md) | Accepted (2026-11-23) | aval is written in Go only; no shell, Python or Node dependency. |
| [0002](0002-internal-layering.md) | Accepted (2026-11-23) | `internal/` is layered as leaves, `core`, `ui`, `ui/cli`, `cmd`, and a test enforces the edges. |
| [0003](0003-pre-push-scans-ci-tests.md) | Accepted (2026-11-23) | Pre-push scans outgoing commits; CI runs the tests on three operating systems. |
| [0004](0004-hub-writes-nothing-offline.md) | Accepted (2026-11-23) | Opening the hub writes nothing and makes no network call. |
| [0005](0005-cost-aware-context-relay.md) | Proposed (2026-11-23) | The context relay triggers on absolute tokens and cache state, not a window percentage. |
| [0006](0006-i18n-human-output.md) | Accepted (2026-11-23) | Human output is English or Spanish; machine output stays English. |
| [0007](0007-hooks-may-start-a-resolved-tool.md) | Accepted (2026-11-23) | A hook may start an already resolved tool under a timeout, never on its no-op path. |
| [0008](0008-process-boundary-core-memory-desktop.md) | Accepted (2026-11-24) | Core, memory and desktop talk over a versioned process protocol; memory is born in core, desktop in its own repository. |
| [0009](0009-guard-reads-its-allow-list-after-a-match.md) | Accepted (2026-11-28) | The guard hook reads its private allow-list only after a rule matched, so the no-op path does no read. |
| [0010](0010-secrets-live-in-the-os-keychain.md) | Accepted (2026-11-28) | Secrets live in the OS keychain behind a store port, with no plaintext fallback. |
| [0011](0011-gpui-desktop-before-the-tui.md) | Accepted (2026-12-07) | The desktop is built with GPUI in its own repository and ships right after core, before the TUI. |
| [0012](0012-guard-policy-levels.md) | Accepted (2026-12-07) | The guard reads a layered policy (built-in, private global, project that only tightens) with deny, ask and allow levels, loaded lazily. |
| [0013](0013-rewrite-reads-the-secrets-manifest.md) | Accepted (2026-12-07) | The Bash rewrite hook reads `.aval/secrets.manifest` on every call and wraps a declared command in `aval secrets exec --`. |
| [0014](0014-secrets-push-to-dokploy.md) | Accepted (2026-12-07) | `aval secrets push dokploy` reads the app's env and merges the manifest secrets into it; the API key comes from the keychain. |
| [0015](0015-memory-port-adopts-an-own-sqlite-store.md) | Accepted (2026-12-07) | `aval memory` is a port with an own SQLite store by default and Engram as an adapter. |
| [0016](0016-context-tools-stay-behind-ports.md) | Accepted (2026-12-07) | RTK and code-review-graph stay behind ports as adapters with a passthrough fallback; measured savings keep RTK, and the graph is off the hot path. |
| [0017](0017-acp-clients-are-hand-rolled.md) | Accepted (2026-12-07) | The ACP and Codex app-server clients are hand-rolled over one JSON-RPC transport; no SDK, no new dependency. |
| [0018](0018-public-contract-from-the-next-release.md) | Accepted (2026-12-08) | The public contract (config, command line, hooks, generations, deprecation policy) is defined in `docs/contract.md` and guarded by fixtures from the next release, without cutting 1.0.0. |
