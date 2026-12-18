# #436-#438 core reads, second round: deck slides, rich run items, weekly usage

Why: aval desktop's Decks, Plan, Runs and Usage boards need data the first
round (#416) did not return. Specs: issues #436, #437 and #438, the source of
truth for shapes and acceptance criteria. Additive within protocol version 1,
read-only. Sources outside `core/*` are injected through `api.Options`
(ADR 0002): `internal/core/api` may not import `internal/deck`.

## Chain (one PR each from main, merge on green with a "LGTM <url>" from the desktop session)

- [x] **S1 decks.get and plan deck state** (#436): `decks.get` returns the
  parsed spec through an injected `DeckSpec` parser; `plan.ls` items gain
  `deck {state, slides?}` (mtime). Branch `feat/core-reads-05-deck-get`.
- [x] **S2 run items** (#437): run items carry title and commit; test counts wait for a source (#451).
  Branch `feat/core-reads-06-run-items`.
- [x] **S3 usage.week** (#438): the 7-day usage series. Branch
  `feat/core-reads-07-usage-week`.

Every slice: TDD (RED = `unknown method` or a missing field, on an
assertion), rows in `docs/core-protocol.md`, `hello` lists new methods,
`go test ./tests/ -run 'Architecture|Docs'` green, `go test -race` on
`internal/core/api`.

## Out of scope

What each issue lists as out of scope; writes stay CLI.
