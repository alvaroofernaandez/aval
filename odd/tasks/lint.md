# Native `aval lint` (issue #5, v0.6.0)

Replaces `npx agnix` (tests/agnix_test.go, the `agents` row of the dev check
table, the pins in workflows_test.go and docs/devmode.md) with a Go linter that
needs no Node, no network and never skips.

## Design
- `internal/lint`: a leaf. `Rule{ID, Severity, Check(fs.FS, Options) ([]Finding, checked)}`;
  `Run(fsys, rules, opts)` returns findings plus how many files each rule saw.
- Rules: `skill-frontmatter` (error), `md-links` (error), `hook-commands`
  (error), `mcp-json` (error), `agent-rules-duplicates` (warning).
- `Options` carries the aval commands and hook names, supplied by cmd/aval, so
  the leaf imports nothing.
- An unreadable file is a finding, never a silent skip. A rule that cannot run
  (no hook list given) is an error finding.
- `aval lint [path] [--json]`: exit 1 on any error; warnings are printed.
- `tests/lint_test.go` TestRepoLintClean runs the built binary on the repo and
  asserts zero errors and that every rule inspected files.

## Tasks
- [ ] RED/GREEN per rule in internal/lint
- [ ] architecture rule + ADR 0002 amendment + model.md
- [ ] `aval lint` command, i18n, usage, docs/cli.md
- [ ] TestRepoLintClean; delete tests/agnix_test.go
- [ ] drop agnix from the check table, workflows_test.go, docs/devmode.md, README
- [ ] differential run against agnix 0.61.0 on this repo
