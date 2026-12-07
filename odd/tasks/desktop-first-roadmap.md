# desktop-first-roadmap: core, then a GPUI desktop, then the TUI

Owner decision 2026-12-07: replace the Herdr desktop app with aval's own as
soon as possible. The desktop is built with GPUI in its own repository and goes
straight on `aval core`; the TUI is built later on the same core.

Why: today the desktop (#21, v0.9.0) is blocked by the whole TUI (#19, v0.7.0)
and its renderer spike (#20) only compares libghostty with xterm.js. Nothing on
the path to the desktop moves until core (#11 -> #12 -> #13) is built.

## New order

| New | Milestone (id) | Was | Issues |
| --- | --- | --- | --- |
| v0.3.2 | Relay hardening and secrets follow-ups (14) | v0.3.1 (tag already shipped 2026-11-29) | #65 |
| v0.4.0 | aval core (3) | v0.6.0 | #11, #12, #13, #14, #46 |
| v0.5.0 | aval desktop (5) | v0.9.0 | #20, #21, #16, #17, #19 |
| v0.6.0 | Agent adapters and ports (2) | v0.4.0 | #136, #10, #7, #6, #5 |
| v0.6.1 | Relay on every runtime (15) | v0.4.1 | #67 to #70 |
| v0.7.0 | Distribution (7) | v0.5.0 | #33, #34, #51, #60, #61 |
| v0.7.1 | Local observability (16) | v0.5.1 | #28, #30, #31, #48 to #50, #71, #74 |
| v0.8.0 | Development workflow (9) | v0.8.0 | #35 to #37, #53 |
| v0.9.0 | aval TUI, remote and personalization (4) | v0.7.0 + v0.9.0 | #15, #18, #47, new tmux/yazi retirement, #52, #38 to #40 |
| v1.0.0 | Stable contract (6) | v1.0.0 | #146 |

Milestone ids stay, so every README link keeps working.

## Tasks

Roadmap (branch `docs/desktop-first-roadmap`, one PR):

- [ ] **R1 ADR 0011**: desktop with GPUI in its own repository, before the TUI; Herdr retirement moves to the desktop; index entry.
- [ ] **R2 README**: stack lanes in `tools/brand/stack.go` (regenerated with `go run ./tools/brand`), the replacement table, the desktop paragraph and the milestones table.
- [ ] **R3 milestones**: titles and descriptions per the table; issues moved.
- [ ] **R4 issues**: version prefixes retitled; `#N (vX · NN)` references in open bodies rewritten; #20, #21, #16, #17, #19 rewritten for the GPUI desktop in the agent-first template; one new issue for the tmux and yazi retirement in the TUI.
- [ ] **R5 roadmap issue #23**: dated amendment, version plan and tracking updated.

Today's queue (one branch and PR each, from `main`):

- [ ] **Q1 #53** output styles `review` and `explica`.
- [ ] **Q2 #136** guard plugin for OpenCode.
- [ ] **Q3 #31** `aval bench` (if the day allows).
- [ ] **Q4 #61** Homebrew tap: config only; the owner creates `homebrew-aval` and the `release` environment token.

Next: **#11** core spike, with its own plan and deck.

## Decisions taken

- Owner 2026-12-07: desktop before the TUI; GPUI as the desktop framework.
- GPUI draws with Metal on macOS, DirectX 11 on Windows and wgpu on Linux (gpui.rs, checked 2026-12-07); the terminal emulation library is the spike's (#20) decision, not this plan's.
- ADR 0008 already puts the desktop in its own repository behind the core protocol, so Rust there does not break ADR 0001 (Go only) here.

## Out of scope

- Any core or desktop code.
- Closed milestones and the titles of issues in milestones that do not move.
