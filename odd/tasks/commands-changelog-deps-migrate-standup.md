# commands: /changelog, /deps, /migrate, /standup and `aval standup --json`

Issue: #36 (v0.8.0 · 02). Chained PRs: 01 `aval standup --json`, 02 the four command files with their content tests.

## Behaviour

- `aval standup --json [--since 24h] [DIR...]` prints one JSON document, offline: commits of the window per repo
  (git log), open tasks (`- [ ] Tn`) of `odd/tasks/*.md` (`core/run.Items`), and the repo notes (`aval notes` reader).
  Default DIR is the current repo. Output is stable: repos in argument order, commits newest first, tasks by file.
- Four Markdown commands in `config/claude/commands/`, linked by the existing directory entry of `install.manifest`.
- No new shell or Python.

## Tasks

- [x] **S1 standup data**: commits in the window, open tasks, notes; stable JSON; works with no network. AC-6, AC-7.
- [x] **S2 standup wiring**: `aval standup` in dispatch, usage and i18n catalogs, docs; a benchmark of 20 repos under 1 s.
- [x] **S3 command files**: `/changelog`, `/deps`, `/migrate`, `/standup` with frontmatter; `aval lint` clean. AC-1.
- [x] **S4 safety tests**: content tests pin approval before writing (AC-2), one dependency at a time and stop at the
  first failure reverting only it (AC-3), rollback plan first (AC-4), non-local database needs confirmation (AC-5),
  no shell or Python files in the folder (AC-8).

## Not in scope

Running migrations in production, bulk dependency updates, publishing changelogs.
