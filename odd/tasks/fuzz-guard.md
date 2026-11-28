# fuzz-guard: `FuzzGuardCommand` for the guard's command analysis

Issue: #45 (v0.3.0 · 14). Closes #45. The other targets (FuzzLessonMatch, FuzzLessonBody,
FuzzHookInput, FuzzPlanGatePath, FuzzRelayCompactInput) and the CI job with the corpus artifact
already exist; the guard (#24) was the missing one.

## Behaviour

- `FuzzGuardCommand` in `internal/agent/guard`: runs `Check` (not `Decide`, which hides a panic)
  over arbitrary text.
- Invariants: no panic; under 50 ms per input; a denied command stays denied when wrapped in
  `sh -c '...'`, prefixed with `VAR=1`, or re-spaced (only for inputs with no quote or backslash,
  where extra blanks cannot change a word).
- Seeds: the commands of the guard's own corpus and the rule tests (anonymised), plus wrapper cases.
- A finding becomes a saved corpus file under `testdata/fuzz/FuzzGuardCommand/` with the fix.
- CI: one more step with `-fuzztime=20s`.

## Tasks

- [x] **F1 target**: `FuzzGuardCommand` with the three invariants and the seeds; 30 s local run.
- [x] **F2 findings**: every failure the run finds is fixed with a regression test.
- [x] **F3 CI**: the step in the `fuzz` job; the workflow test still passes.

## Not in scope

New guard rules.
