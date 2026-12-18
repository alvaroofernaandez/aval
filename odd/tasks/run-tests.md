# #451 test counts of a task run

Why: aval desktop's kanban shows "6 of 9 tests pass" for a run of
`aval run --task`. Spec: issue #451, the source of truth for criteria and files.
Counts are Go packages, as the owner chose: `ok` lines pass, `FAIL\t<pkg>` lines
fail, packages with no test files do not count.

## Source

The agent's Claude Code transcript, which it already writes: no new duty on the
agent. Its folder is `~/.claude/projects/<run path with every non-alphanumeric
byte as ->`. Every `*.jsonl` there modified since the run started is read in
modification order; the last Bash tool call that runs `go test` with no pipe in
its command, and whose result has at least one package line, gives the counts.
A piped command is skipped because a filter (`| tail`, `| rg -v ok`) cuts lines.

## Tasks (one PR, `feat/core-run-tests`, `Closes #451`)

- [ ] **T1 parse**: `run.TranscriptDir(root, path)` and `run.LastTests(dir,
  since)` in `internal/core/run/tests.go`; `cmd/aval/context.go` uses
  `run.TranscriptDir` instead of its own copy of the naming. RED: a fixture
  transcript with an unpiped `go test` reports no counts.
- [ ] **T2 record**: `run.Run.Tests` (`{passed, total}`, omitted when zero);
  `Runner.Transcripts` (the projects root, empty disables) is read by `Track` on
  each agent event and saved when the counts change. `cmd/aval/run_task.go` sets
  it to `~/.claude/projects`. RED: a tracked run whose transcript has a test
  run keeps no counts.
- [ ] **T3 serve**: `RunInfo.tests` in `runs.ls` and `run.changed`, present only
  when recorded; the row in `docs/core-protocol.md`. RED: the field missing
  from the `runs.ls` result.

## Out of scope

Runners other than `go test`, `go test -json`, agents other than Claude Code,
counts of single tests.

## Risk

Claude Code may cut a very long tool output; the counts then miss the packages
it dropped. Not checked against a real cut output.
