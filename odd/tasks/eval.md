# eval: `aval eval`, deterministic rule-compliance tests

Issue: #37 (v0.8.0 · 03). Unblocked by the guard (#24), the done-gate (#26) and the Claude hook payloads (#9).

## Behaviour

- `internal/eval` is a leaf: scenario types, the `Runner` seam, the comparison and the report. It imports nothing internal.
- A scenario is a script of steps. A step is a real hook payload (JSON as Claude Code sends it), the hook name, the
  `AVAL_HOOK_PROFILE` and the expected reaction: `deny`, `block` or `allow`, an optional reason fragment and the exit code.
- The decision is read from the hook output: `hookSpecificOutput.permissionDecision` (PreToolUse), top-level `decision: block` (Stop),
  empty stdout is `allow`.
- `aval eval [--suite X] [--json]` runs the default suite through the in-process `run` seam: the real `aval hook <name>` code, the
  real profile table, a temp HOME and temp repo per scenario. No network, no model, no config read.
- Hooks are untouched: only the command table and a leaf package are added.
- Exit 1 when a scenario fails. `--json` reports passed, failed and skipped with expected vs actual per failing step.
- A scenario that needs a tool the machine lacks (`go` for the done-gate) is `skipped`, never `passed`.

## Findings

- There is no `design-gate` hook and no `aval design ack` command in this repository at this commit (`aval design` is an unknown
  command; `design-gate` only appears in plans and profile docs). AC-3 cannot be tested against a real gate; the plan-gate
  (edit denied until the plan has a deck) is the repo's edit gate and gets the scenario instead. AC-3 stays open.

## Tasks and acceptance criteria

- [x] **E1 package + guard**: RED `TestRunReportsAGuardThatLetsRmRfThrough` (a fake runner that allows; the scenario expects deny; report is failed with expected deny, actual allow). AC-1.
- [x] **E2 command + default suite**: RED `TestEvalCommandPassesTheDefaultSuite` (in process, real hooks: guard deny `rm -rf /`, guard allow, plan-gate). AC-2.
- [x] **E3 profile**: RED `TestProfileDecidesMinimalVersusStrict` (done-gate off under minimal, active under strict). AC-6.
- [x] **E4 Stop**: RED `TestStopBlocksOnceThenAllowsWithStopHookActive` (real done-gate, broken Go test). AC-4.
- [x] **E5 JSON + suites**: RED golden `TestEvalJSONReport` and `TestEvalSuiteFilter`. AC-5.
- [x] **E6 determinism + offline**: RED `TestTwentyRunsGiveTheSameReport`, `TestEvalUsesNoNetwork` (default transport replaced by a failing one), real-binary smoke in `tests/`. AC-7, AC-8, AC-2.
- [x] **E7 docs**: ADR 0002 amendment, `archRules`, model, guide, generated CLI docs.

## Not in scope

A design-gate hook or `aval design` (not in the repo), evaluating model output, a binary-spawning runner (the in-process seam runs the same hook code).
