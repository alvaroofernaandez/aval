# repo-memory: a small per-repo memory, a hook spawn guard and a docs path guard

Issue: #160.

Idea source: the session journal and knowledge doctor of rsc-harness
(analysed 2026-12-02). Only the light parts are taken.

Why: Engram is cross-project and searchable, but what holds for one repo right
now (a gotcha, a decision, the next step) goes stale silently. Hooks must not
spawn processes on their no-op path (ADR 0007), and nothing measures it. Paths
named in AGENTS.md and the ADRs can rot without a failing test.

## Behaviour

- **Memory file**: `<repo>/.aval/notes.md`, ignored by its own
  `.aval/.gitignore` (`*`, works in worktrees), one entry per line:
  `- [YYYY-MM-DD] decision|gotcha|next: text (evidence: path)`. Evidence is
  optional.
- **`aval notes add <kind> <text> [--evidence path]`** appends an entry, then
  prunes: entries older than 60 days, entries whose evidence path no longer
  exists, then the oldest until there are at most 25 entries and 2 KB.
  **`aval notes`** prints the file. Text that `relay.Redact` would change is
  refused (the command wires it; `internal/agent/notes` stays a leaf).
- **Injection**: the `repo-profile` SessionStart hook appends the file, `next`
  first, then `gotcha`, then `decision`, truncated at 2 KB. One file read and at
  most 25 stats; no config, no exec, no network. No file, no output.
- **Hook spawn guard**: a repo test runs every `aval hook <name>` on its no-op
  input with PATH set to logging shims (git, rtk, gofmt, sh and the tools the
  hooks name) and fails if any shim ran.
- **Docs path guard**: a repo test extracts backticked repo paths from
  AGENTS.md, `.agents/DESIGN.md`, ARCHITECTURE.md and README.md and fails on one
  that does not exist. ADRs are left out: they record decisions, and a package
  they name may be gone or still to come.

## Tasks

- [x] **M1 store**: `internal/agent/notes` (parse, add, prune, render), pure,
  table tests.
- [x] **M2 command**: `aval notes` and `aval notes add`, i18n text, self-ignoring `.aval/`.
- [x] **M3 injection**: repo-profile appends the rendered memory; hot-path test.
- [x] **M4 spawn guard**: `tests/hook_spawn_test.go`.
- [x] **M5 docs guard**: `tests/docs_paths_test.go`, fix any broken path found.
- [x] **M6 docs**: guide section, CHANGELOG, skill note so agents call
  `aval notes add` for repo facts and Engram for the rest.

PRs: M1+M2+M3 · M4+M5+M6.

## Decisions taken

- Owner (2026-12-02): go ahead with the light memory plus the hook cost and
  docs path ideas.
- Engram stays the cross-project store; this file holds only what is true for
  this repo now.

## Out of scope

- The rsc-harness wiki (inbox/raw/wiki), team sync, lesson scoring, git-state
  journaling: the relay capsule already carries branch, commits and plan.
- The `aval memory` port over Engram (#7): separate, heavier; notes stay a plain file.
- An `aval doctor docs` command for user projects (later, if the guard proves
  useful).
