# core-pty-spike: persistent PTYs in Go, measured against tmux and Herdr (#11)

Goal: decide with measurements whether aval core can own its terminals. A Go
PTY that stays alive with no client, keeps its output in a bounded ring and
takes a client back; an OSC 7501 parser for agent state; a bench against tmux
and Herdr; a dated report with GO or NO-GO applying the issue's criterion.

Time box: 2 weeks from 2026-12-07. Issue #11, milestone v0.4.0 · aval core.

Facts this plan relies on (checked 2026-12-07):
- No PTY library in `go.mod`; `internal/herdr` holds only a mods test. The
  de-facto Go PTY library is `github.com/creack/pty` (v1.1.24, latest).
- The repo names OSC 7501 (`odd/tasks/herdr-migration.md`,
  `skills/aval-herdr/SKILL.md`) but never its byte format.
- `internal/term/*` is a leaf family in `archRules`: a new
  `internal/term/pty` needs no ADR change.
- On PATH: tmux 3.6a, Herdr's client `hc` 0.1.23 (no `herdr` binary).
- `tests/test_hygiene_test.go` forbids `time.Sleep` in tests.

## Scope

- IN: `internal/term/pty` (ring, session, OSC parser), its tests, a
  build-tagged bench, the report in `docs/decisions/`.
- OUT: the domain model (#12, another agent), the socket API (#13), ConPTY,
  a terminal emulator, any change to tmux or Herdr config.

## Tasks

- [x] **T1 ring**: bounded scrollback with absolute offsets; reading from an
      offset older than the ring returns from the oldest byte kept. RED: a
      write larger than the capacity keeps only the newest bytes.
- [x] **T2 session** (`//go:build !windows`): start a program on a PTY
      (`creack/pty`), pump its output into the ring with or without clients,
      attach from an offset, detach. RED: detach, output arrives, reattach
      reads it. Then 100 detach and reattach cycles with the child alive.
- [x] **T3 OSC 7501 parser**: streaming, sequences split across reads, BEL
      and ST terminators, unknown states and other OSC ignored, payload
      capped. Table tests; then 100 transitions through a real PTY from a
      test agent (the test binary re-executed, no shell script).
- [x] **T4 bench**: `go test -tags ptybench -run TestPTYBench -v -count=1
      ./internal/term/pty/`. Same protocol for each target: a raw-mode client
      in a PTY the bench drives. Key-to-echo p50 and p95 (1000 samples),
      time to paint a 10 MB burst, RSS and idle CPU of the server, load
      average per run. tmux on a private socket; Herdr through one throwaway
      `hc` terminal that the bench removes. A missing tool is SKIPPED, never
      a number.
- [x] **T5 report**: `docs/decisions/2026-12-07-core-pty-spike.md` with the
      table and GO or NO-GO. NO-GO: the prototype leaves the tree and the PR
      carries only the plan and the report.

## Outcome (2026-12-07)

NO-GO: the prototype's p95 key-to-echo was over 1.5 x tmux in 4 of 5 bench
runs (0.15 to 0.23 ms against 0.09 to 0.15 ms). Persistence and OSC 7501
were 100 of 100. The prototype and the bench live on the branch
`spike/core-pty-prototype`, outside the main tree. The full report, with
the numbers and the load per run, is
`docs/decisions/2026-12-07-core-pty-spike.md`.

Amended the same day by the owner: GO on an absolute criterion (p95
key-to-echo under 2 ms, persistence and OSC 7501 unchanged). The prototype
lands in the main tree in chained PRs; the OSC 7501 format below was
replaced by the real one in #234 (see the report amendment).

## OSC 7501 format (verified in #234)

`ESC ] 7501 ; state=<state>[:key=value...] BEL` (or `ESC \`), as Claude Code
sends it; `<state>` is `idle`, `working`, `done`, `blocked`, `error` or
`clear`. Anything else is ignored. The first guess (`ESC ] 7501 ; <state>`)
was wrong.

## Go or no-go (the issue's criterion, applied literally)

GO only if: aval p95 key-to-echo <= 1.5 x tmux p95 and <= 16 ms; the session
survives 100 of 100 disconnections; OSC 7501 is detected in 100 of 100
transitions. Otherwise NO-GO: keep Herdr and document.

## Decisions

- `creack/pty` instead of raw `x/sys/unix` ioctls: it is the standard and
  covers darwin and linux openpty and controlling-tty setup.
- The bench is a build-tagged test in the same package instead of
  `tools/ptybench`: `tools/*` may import nothing internal.
- The bench's socket server and client live in the bench file only: #13 owns
  the real socket API.

## Risks

- The machine is loaded by other builds: every run records the load average.
- Herdr's server is the user's live one: its RSS and idle CPU include every
  other terminal, so they are not comparable and are labelled so.
