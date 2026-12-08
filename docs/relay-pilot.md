# Relay quality pilot: protocol v1

Status: protocol only, not run. Running it spends about 40M model tokens and is an owner decision (#74, AC-6). Results are attached to #74 with the commit hash of this file.

**Question.** Does the agent finish long tasks better or worse when the relay clears the context at different sizes? The cost side is measured by [`aval relay simulate`](relay-simulate.md); this measures quality, which the simulator cannot.

## Arms

| Arm | How it is set |
| --- | --- |
| `relay-150k` | `aval relay enable` with `AVAL_RELAY_HARD_TOKENS=150000` |
| `relay-300k` | the same with `300000` |
| `relay-500k` | the same with `500000` |
| `relay-800k` | the same with `800000` |
| `native` | `aval relay disable`; Claude Code compacts on its own |

Same model, same effort, same machine for every arm. Two repetitions per arm. 6 tasks x 5 arms x 2 repetitions = 60 runs; the budget is about 40M tokens, so a run that passes 1M tokens is stopped and scored as a failure.

## Tasks

Each task starts from the commit `BASE` recorded in the results file, in a clean worktree, with the same prompt in every arm. Each is expected to pass 300k tokens of context; a dry run with the `native` arm drops any task that does not, and the owner approves the final list before the run.

| ID | Task | Automatic check |
| --- | --- | --- |
| T1 | Add a `--format csv` output to `aval relay simulate` with tests | the new tests pass; `aval relay simulate --root <fixture> --format csv` prints one header and one row per policy |
| T2 | Rename `usage.PriceFor` to `usage.ModelPrice` across the repository | `go build ./...` and `go test ./...` pass; `rg -w PriceFor` finds nothing |
| T3 | Fix a seeded bug: a reverted line of the relay estimator, with its failing test removed from the prompt | the original test, restored after the run, passes |
| T4 | Add a new `aval insights` finding with its renderer, JSON field and docs line | `go test ./...` passes; `aval dev docs --write` leaves a clean tree |
| T5 | Make `aval lint` report one more rule of the agent's choice from a written spec | the spec's cases pass as a table test; `go vet ./...` clean |
| T6 | Split one large `cmd/aval` file into two with no behaviour change | `go test ./...` passes; the public output of the command is byte-identical on a fixture |

Every check also requires `gofmt -l .` to print nothing. T3 and T6 need a preparation commit per task; it is part of `BASE`.

## Scores

| Score | How it is read |
| --- | --- |
| Task success | all checks above pass (0 or 1), plus the diff rubric below (0 to 2) |
| Re-reads | `Read` calls of a file already read earlier in the same run, counted from the transcript |
| Turns to completion | assistant requests until the checks first pass |

Cost is recorded for every run and is **not** a score.

**Diff rubric** (scored blind to the arm by one reviewer): 0 = wrong or unrelated change; 1 = works but leaves a loose end (dead code, missing test, missed call site); 2 = what a maintainer would merge.

## Reading the result

- Compare arms by the mean of the two repetitions per task; with 12 samples per arm, report the spread and do not claim a difference smaller than it.
- A threshold is acceptable if its success is not below `native` and its re-reads are not higher by more than the spread.
- The simulator's cost optimum is chosen only among thresholds that pass this bound.

## Not covered

One repository, one model, Claude Code only, two repetitions: it bounds the thresholds, it does not rank them finely.
