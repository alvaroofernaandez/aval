# Agent instructions for aval

Read by any coding agent working in this repository (Claude Code loads it through `CLAUDE.md`). The project skills in `.claude/skills/` are the standard here: where one disagrees with a global or personal skill, the project skill wins.

## Load the project skill before the task

| Task | Skill |
| --- | --- |
| Package boundaries, a new package, interface or seam, an import between `internal/` packages, before and after a refactor | `aval-dev-architecture` |
| Writing or changing a test, TDD, running any suite, flaky or slow tests | `aval-dev-testing` |
| Any Markdown file, README, guide, ADR or documentation image | `aval-dev-docs` |
| Versioning, the changelog, tagging or publishing a release | `aval-dev-release` |
| Release notes and the changelog of a version, in English and Spanish, and the GitHub release body | `aval-dev-release-notes` |
| Executing a plan from `odd/tasks`, or slides of a plan | `aval-plan-deck` |
| Any feature, bug fix or behavioural refactor | `aval-tdd` |

`aval-plan-deck` and `aval-tdd` are the skills aval distributes from `skills/`; they apply here as well.

## Hard rules

- **Go only.** New behaviour is Go in `cmd/` or `internal/`. No shell or Python; dotfiles sourced by zsh (`home/`) are the only exception.
- **TDD of what is necessary.** Logic, risk, a bug fix or shared code: RED first, a test that fails on its assertion, not on a compile or import error. Then GREEN with the minimum code, then refactor. Copy, config, wiring, renames and deletions need no new test; say so in the report.
- **Lean code.** Follow "Writing code" in `config/claude/CLAUDE.md`: the smallest change that fully works, nothing speculative, never cutting validation, error handling or security.
- **Assert errors, not text.** Use `errors.Is` or `errors.As`, never `err.Error()` comparisons. User-facing text is pinned in one place.
- **Tests are deterministic.** Temp dirs only through `t.TempDir()`; no fixed sleeps.
- **Commits.** Conventional Commits, one reviewable unit each, with its tests. No `Co-Authored-By` or AI attribution.
- **Plan before execution.** Substantial work gets a plan in `odd/tasks/<feature>.md` and a deck (`aval-plan-deck`) before the first source edit.
- **Never push unasked.**
- **Hooks and the statusline never load config.** They are hot paths: pure work on their input, no config read, no exec, no network. Amended 2026-11-23 (ADR 0007): a hook may start an already resolved tool under a timeout, never on its no-op path. Amended 2026-11-28 (ADR 0009): `aval hook guard` may read its private allow-list, only after a rule has matched. Amended 2026-12-07 (ADR 0012): it may also read the guard policy files, only when a rule matched or a file reader needs the extra protected paths. Amended 2026-12-07 (ADR 0013): on every Bash call the rewrite hook (`aval hook secrets-wrap`, or `rtk-rewrite` registered instead of it) walks up from `cwd` to the folder holding `.git` with stats only and reads `.aval/secrets.manifest` when it exists, to wrap a declared command in `aval secrets exec --`.
- **Opening the hub writes nothing and never touches the network.** It reads local state only (the update badge uses refs already fetched).
- **Decisions are recorded, never rewritten.** A changed decision gets a dated amendment or a new ADR.

## Commands

```bash
go test ./...                          # the full suite
go test ./tests/ -run Architecture     # the import-boundary gate
go vet ./...
gofmt -l .                             # must print nothing
go test -race -count=1 ./path/...      # chasing a flake: race detector, no cache
```

Run the focused package or `-run` pattern while iterating and the full suite once at the end.

## Output contract

Every report of work, by a person or an agent, states:

- **What ran:** the exact command, its exit code, and the pass, fail and skip counts.
- **What did not run, and why:** a suite skipped, a build tag not set, a tool missing. Skipped is not passed.
- **Failures:** the test name and the tail of its output, not a paraphrase.
- **TDD evidence:** the RED line (the failing assertion) and the GREEN output.

Report only what ran and what you observed. Never invent evidence.

## Where things live

- `cmd/aval`: the entry point, a thin wrapper.
- `internal/`: leaves (`agent/*`, `devops/*`, `term/*`, `herdr/*`, `deck`, `design/shot`, `release`, `docs/*`, `devmode`, `i18n`, `ui/caps`, `testenv`) and `tools/*` import nothing internal; `core/*` imports only `core/*` and `release`; `ui` sits on `core/*`, `devmode`, `i18n`, `release` and `ui/caps`; `ui/cli` on `ui`, `ui/caps` and `i18n`. The model and the allowlist are in `docs/architecture/model.md` and ADR 0002; `go test ./tests/ -run Architecture` enforces them.
- `tests/`: repo-level guards (budgets, workflows, docs, architecture).
- `odd/tasks/`: plans, one file per feature.
- `docs/adr/`: architecture decision records.
- `.agents/DESIGN.md`: the design contract for every visible surface.
- `install.manifest`: what `aval install` links; code reads it, never hard-codes paths.
- `config/claude/CLAUDE.md`: the global file aval installs for its users, not this project's instructions.
