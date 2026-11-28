# cli-docs: `docs/cli.md` generated from the command table

Issue: #56 (v0.3.0 · 22). Closes #56.

Why: the command list lives in `commands` (`cmd/aval/core_usage.go`), the README repeats it by hand
and the guide describes it again. A new command means three edits and the docs fall behind.

## Behaviour

- One table feeds the usage text, `aval <cmd> --help` and the generator: `commands` plus the
  summary keys. No new dependency, no cobra.
- `aval dev docs [--write]` renders `docs/cli.md` in English: index by group, one section per
  command with its summary, usage and flags; then the global flags. Without `--write` it prints
  the document; with it, it writes the file.
- Flags are read from the real `flag.FlagSet` (`VisitAll`): the global set and install's set are
  built by one function each, shared with the parser, so a new flag shows up by itself. Commands
  that parse their own arguments by hand document the `args` string of the table.
- `aval <cmd> --help` prints the same block the command has in `docs/cli.md`.
- Output is sorted by the table order and group order, with `\n` line ends, so it is identical on
  every OS.

## Tasks

- [ ] **C1 generator**: RED `TestCLIDocs_RendersGroupsAndFlags` (golden for a test table), then the renderer.
- [ ] **C2 drift**: `TestCLIDocsInSync` against `docs/cli.md`; the message names `aval dev docs --write`.
- [ ] **C3 coverage**: `TestCLIDocs_EveryDispatchedCommandIsInTheTable` reads the Go syntax of the dispatch; both directions.
- [ ] **C4 help**: `aval <cmd> --help` equals the section in `docs/cli.md`.
- [ ] **C5 docs**: README links `docs/cli.md` instead of the command table; guide link; benchmark under 200 ms.

## Decisions

- Real FlagSets only where a command has one (the global set and install). The rest keep the
  table's `args`; moving every command to a FlagSet is a separate change.

## Not in scope

cobra, man pages, completion, package API docs.
