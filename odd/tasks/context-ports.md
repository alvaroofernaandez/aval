# Context ports: RTK and code-review-graph (issue #6)

Goal: the two external tools that shape the agent's context, RTK (command
output filtering) and code-review-graph (impact graph), sit behind Go ports
with a passthrough fallback, a reusable contract each, a measuring command
(`aval bench context`) and an ADR that decides keep, absorb or drop with the
measured figures.

Package: `internal/agent/contextport`, a leaf under the `agent/*` rule (the
issue says `internal/contextport`; a new top-level family needs an ADR 0002
amendment, and `internal/agent/memory` set the same precedent). ADR number: the
issue says `docs/decisions/`; ADRs live in `docs/adr/`.

## Slice 1 — OutputFilter port, passthrough, rtk adapter, hook wiring
- [x] `OutputFilter` (Name, Available, Version, Rewrite, Filter) and
      `RunFilterContract`: Filter never returns more bytes than the raw run
      and a missing tool is no error. RED first.
- [x] `Passthrough` and `RTK` (injected `Runner`; simulated rtk in tests, live
      test against the real binary with a throwaway HOME so `history.db` of
      the owner is untouched)
- [x] `aval hook rtk-rewrite` takes its filter from `contextport.Select`; empty
      PATH degrades to pass-through, exit 0, no output
- [x] hook timing test under 20 ms with rtk adapter and passthrough

## Slice 2 — CodeGraph port and crg adapter
- [x] `CodeGraph` (Name, Available, Impact), `RunGraphContract`
- [x] `Passthrough` graph and `CRG` over `code-review-graph detect-changes`
      (JSON); live test builds a graph in a temp repo with a throwaway HOME

## Slice 3 — `aval bench context`, ADR
- [ ] fixed corpus in a seeded temp repo, bytes and ms with and without rtk
- [ ] table and `--json`, tested with simulated adapters
- [ ] ADR 0015, measured on this machine; docs/cli.md regenerated

Not done: native rewrite of RTK or the graph; "reference queries" of the graph
(crg exposes them only through MCP, not its CLI); agent answer quality.
