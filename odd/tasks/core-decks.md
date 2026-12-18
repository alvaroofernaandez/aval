# Deck check and build over the core (#494)

aval-desktop #12 (Decks page) needs to check a spec and build its PDF from the
core: problems with their slide number, and the progress of each build step.
`decks.get` already gives the preview.

Two chained PRs: `feat/core-decks-01` > `-02`. Worktree `.claude/worktrees/core-decks`.

## Design

- `internal/deck` stays a leaf. `api.Options` gets two seams wired in
  `cmd/aval`: `DeckCheck(r io.Reader) []DeckProblem` (nil for a valid spec)
  and `DeckBuild(spec, pdf string, step func(string)) ([]DeckProblem, error)`.
  A non-empty problem list is the spec's fault (`bad_request`), and an error is
  `internal`.
- `api.Error` gains `Data any` (`data`, omitted when nil), additive within
  version 1.
- The spec is found as `decks.get` finds it (`findSpec`), and the PDF is
  `<dir>/<name>.pdf`, the path `decks.ls` reports.
- `deck.BuildOptions.Step` is called with `validate`, `render`, `layout` and
  `print`. The core sends `deck.progress {name, step}` for each, then `done`
  with `pdf` once the file is written. The overflow error exposes its slide
  numbers (`OverflowError.Slides`) so the core can turn them into problems.
- A call blocks its connection until it ends, because calls on one connection
  are sequential. Events reach the subscriber's writer goroutine meanwhile.

## Tasks

- [x] **T1** (PR 1) `decks.check`, `aval deck check --json` + docs
- [ ] **T2** (PR 2) `Error.Data`, `deck.BuildOptions.Step`, `OverflowError`, `decks.build`, `deck.progress` + docs

## Out of scope

`decks.get` changes, the plan gate from `decks.build`, cancelling a build.
