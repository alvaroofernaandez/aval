# Core: prompt on blocked, ui.ls, terminal.exit, diff.changed (aval#412)

Four additive protocol gaps (version 1 unchanged), one chained PR each. Spec: issue #412.

## PR 1 - G4 prompt on blocked
- [ ] pty: `Report{State, App, Kind, Msg, Title}` parsed from OSC 7501 (`Msg` base64, invalid UTF-8 replaced); `Session.onState` takes it
- [ ] api: `Sink.AgentState(state, Prompt)`; `agent.state` and `agents` gain `kind`, `msg`, `tool`; a state without msg clears them
- [ ] `tool` = word after `approve ` before `:` (hypothesis: only Claude Code wording observed)
- [ ] docs/core-protocol.md and conformance `agent-state-prompt.json`

## PR 2 - G5 ui.ls
- [ ] `ui.ls` -> `[{id,kind,rev,payload,answered}]` in creation order; docs

## PR 3 - G6 terminal.exit
- [ ] event `terminal.exit {terminal, exit_code}` after the last output and after `model.changed` state; never dropped; filter-aware
- [ ] queue test, docs, conformance `terminal-exit.json`

## PR 4 - G7 diff.changed
- [ ] `review.watch` / `review.unwatch {cwd}`; event `diff.changed {root}` at most 1/s per root
- [ ] one shared poller per root (git status porcelain -z plus size and mtime), stops with the last watch or hang-up
- [ ] docs, conformance `diff-changed.json`

## Gates
`go test -count=1 ./...`, `-race` on touched packages, `go vet ./...`, `gofmt -l .`, `go test ./tests/ -run 'Architecture|Docs'`.
