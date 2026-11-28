# done-gate: a Stop gate that checks the code before "done"

Issue: #26 (v0.3.0 · 04). Closes #26. Gated by the hook profile (#27): it runs only under `strict`.

## Behaviour

- `aval hook done-gate mark` (UserPromptSubmit) saves the turn-start state in aval's cache: HEAD and a
  hash of every dirty file.
- `aval hook done-gate` (Stop):
  1. `stop_hook_active: true` -> exit 0, no output. It never blocks twice in a row.
  2. Code files changed in the turn = commits since the marker plus files whose content differs from the
     marker. Docs, JSON and other config do not count. No code files -> no output, nothing run.
  3. Commands come from what the repo is (detected from the files, not from `repoprofile`'s prose):
     Go `go vet` and `go test` on the changed packages only; TypeScript `tsc --noEmit` and `vitest related`
     or `jest --findRelatedTests`; Python `pytest` on the changed test files. Nothing detected -> no block.
  4. A total budget (90 s, `AVAL_DONE_GATE_BUDGET` seconds). Out of budget -> no block, a `systemMessage`
     says the check was partial.
  5. A failure -> `{"decision":"block","reason":...}` with the failing lines (test names first), cut to a
     maximum number of lines.
- Git, the runner and the clock sit behind interfaces; the fast path (no code change) is under 20 ms.

## Tasks

- [ ] **D1 classify**: which changed files count as code.
- [ ] **D2 commands**: scoped Go, TypeScript and Python commands; nothing detected means none.
- [ ] **D3 gate**: stop_hook_active, no-change path, block with the reason, truncation, budget and partial warning.
- [ ] **D4 turn marker**: `done-gate mark` and the changed-since-marker computation.
- [ ] **D5 wiring**: `aval hook done-gate [mark]`, the Stop and UserPromptSubmit entries in settings.json, usage text, docs.

## Not in scope

Running the full suite, fixing failures, replacing CI or pre-push, blocking more than once per turn.
