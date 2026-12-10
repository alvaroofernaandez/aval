# #416 core read methods: decks, plans, memory, runs, 5h usage

Why: aval desktop (G9: plan checklist, decks, kanban, memory search, usage
view) must never parse CLI text or read core's files. Spec: issue #416, which
is the source of truth for shapes, acceptance criteria and files. Additive
within protocol version 1; read-only (writes stay CLI, owner decision D5).
Sources are injected through `api.Options`, because `internal/core/api` may
not import `internal/agent/*` (ADR 0002).

## Chain (one PR each, base = the previous slice, merge on green in order)

- [ ] **S1 decks and plans**: `decks.ls`, `plan.ls`. Branch
  `feat/core-reads-01-decks-plans`.
- [ ] **S2 memory**: `memory.search` (limit default 20, max 100; blank query
  `bad_request`). Result shape `id, project, type, scope, title, content,
  topic_key?` stays stable when memory splits into its own repository.
  Branch `feat/core-reads-02-memory`.
- [ ] **S3 runs and event**: `runs.ls`, `run.changed` (poll the runs dir once
  per second only while a subscriber exists; never dropped). Branch
  `feat/core-reads-03-runs`.
- [ ] **S4 usage window**: `usage.window`; conformance case
  `runs-and-usage-window.json`. Branch `feat/core-reads-04-usage-window`.
  `Closes #416`.

Every slice: TDD (RED = `unknown method "<name>"` on an assertion), rows in
`docs/core-protocol.md` (the #413 doc guard fails otherwise), `hello` lists
the method through the `methods` map, `go test ./tests/ -run Architecture`
green, `go test -race` on `internal/core/api`.

## Out of scope

Everything the issue lists as out of scope: writes, per-project usage
breakdowns, a `usage.changed` event, hub read methods.
