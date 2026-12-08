# aval init: bootstrapping a new repository

Issue: #35 (v0.8.0 · 01). Blocker #8 is merged.

## Behaviour

`aval init [--dry-run]` detects the stack of the current folder, proposes `CLAUDE.md`, `AGENTS.md`,
`.worktreeinclude` and `odd/tasks/`, shows every change as a unified diff, and writes only after the person
approves. `--dry-run` prints the diff and stops. An existing file is never touched: a patch is shown instead.
A second run finds nothing to change.

## Design decisions

- Detection stays in `internal/agent/repoprofile`: a structured `Detect(dir) []Stack` next to the prose `Profile`.
  The planner lives in the same package (`init.go`), so no new package and no new import edge (ADR 0002 untouched).
- `internal/core/agentcfg` (#8) is not imported: it renders aval's own global config and `core/*` cannot be
  imported by a leaf `agent/*` package. Its convention is followed instead: Claude reads `CLAUDE.md`, Codex,
  OpenCode and Pi read `AGENTS.md`, so both files are proposed.
- Approval is an injectable `Approver`; the CLI reads `y/N` from stdin, anything else (EOF included) is no.
- Existing file: never written. The proposal is the missing lines appended, rendered as a patch (`git apply --unidiff-zero`).
- The task template is `odd/tasks/template.md.tmpl`: not `*.md`, so the plan gate, statusline and repo profile never read it as an open plan.

## Tasks

- [ ] **I1 detect** (PR 1, `feat/aval-init-01-detect`): `repoprofile.Detect` returns Node, Go and Python stacks with their test, lint, typecheck and dev commands.
- [ ] **I2 propose** (PR 2, `feat/aval-init-02-propose`): `Propose` builds the files and diffs; `Apply` writes new files only through the `Approver`; existing files give a patch; `.worktreeinclude` warns on files not in `.gitignore`; `odd/tasks` template; idempotent.
- [ ] **I3 command** (PR 3, `feat/aval-init-03-command`): `aval init [--dry-run]` wiring, usage and i18n, guide section, 500 ms benchmark.

## Acceptance criteria

| AC | Criterion | Test |
| --- | --- | --- |
| AC-1 | Go repo: `CLAUDE.md` proposal has `go test ./...` and the detected commands | `TestProposeGoClaudeMd` |
| AC-2 | No write without approval; `--dry-run` only shows the diff | `TestApplyDeclinedWritesNothing`, `TestInitDryRun` |
| AC-3 | Existing `CLAUDE.md` is not overwritten; a patch is proposed | `TestProposeExistingClaudeMdIsPatched` |
| AC-4 | `.worktreeinclude` lists local files and warns when not in `.gitignore` | `TestProposeWorktreeInclude` |
| AC-5 | `odd/tasks/` gets a valid template | `TestProposeTaskTemplate` |
| AC-6 | Two runs give the same result | `TestInitIdempotent` |
| AC-7 | Node, Python and Go give different, correct commands | `TestDetectStacks`, `TestProposeCommandsPerStack` |
| Perf | Detection and proposal under 500 ms | `BenchmarkPropose` plus a budget test |

## Not in scope

Installing dependencies, configuring CI or hooks, creating the remote repository.
