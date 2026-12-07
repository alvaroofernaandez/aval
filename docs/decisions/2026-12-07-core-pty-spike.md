# Core PTY spike (#11): NO-GO on the fixed criterion

Date: 2026-12-07. Issue #11, milestone v0.4.0 · aval core. Plan:
[`odd/tasks/core-pty-spike.md`](../../odd/tasks/core-pty-spike.md).

## Decision

**NO-GO.** The prototype's p95 key-to-echo was more than 1.5 times tmux's
in 4 of 5 runs. The other two conditions held: 100 of 100 disconnections
and 100 of 100 OSC 7501 transitions. The issue fixed the criterion in
advance, and it says to keep Herdr and document. The prototype leaves the
main tree: it is not part of this PR and lives only on the branch
`spike/core-pty-prototype`.

## What was built (on the prototype branch only)

- `internal/term/pty`, a leaf package covered by the `internal/term/*` rule
  in `archRules`. PTY code is `//go:build !windows`, so
  `GOOS=windows go vet ./...` passes. ConPTY was out of scope.
- `Session` starts a program on a PTY with `github.com/creack/pty` v1.1.24.
  A pump reads the PTY into a bounded `Ring` (absolute offsets, newest bytes
  kept) whether or not a client is attached. `Attach(offset)` resumes a
  client, and `Close` on a client leaves the program running.
- `OSCParser` is streaming and handles sequences split across reads.
- The bench is a build-tagged test: the same protocol for every target, and
  a raw-mode client in a PTY that the bench types into.

## OSC 7501 format (defined by this spike)

The repository names OSC 7501 (`odd/tasks/herdr-migration.md`) but never its
bytes, so the spike defined the smallest format:
`ESC ] 7501 ; <state>` ended by `BEL` or `ESC \`, where `<state>` is one of
`working`, `blocked`, `done` or `idle`. Anything else is ignored, and a
payload over 64 bytes is dropped. **Unverified:** whether this matches the
bytes Claude Code sends to Herdr. #12 and #13 must check it against a real
capture before relying on it.

## Reproduce

```bash
git switch spike/core-pty-prototype
go test ./internal/term/pty/                                   # persistence and OSC tests
go test -tags ptybench -run TestPTYBench -v -count=1 ./internal/term/pty/ \
  -args -ptybench.json=bench.json                              # the bench, about 35 s
```

The bench detects `tmux` and `hc` on PATH and reports a missing one as
SKIPPED, with no number. tmux runs on a private socket (`-L ptybench-<pid>`,
`status off`). Herdr runs as one throwaway `hc` terminal on the person's live
herdr-core, which the bench kills and removes afterwards.

## Protocol

- **Key-to-echo:** the client of each target (`tmux attach`, `hc attach` and
  the prototype's Go client over a unix socket) runs in a PTY. In it, a
  shell starts a raw-mode program that writes back every key itself, so a
  tty echo can never satisfy the wait. A check with that program discarding
  keys timed out on all three targets. The bench takes 1000 samples after 20
  warm-up keys, with a 10 ms pause between keys.
- **Burst:** the time from typing
  `head -c 10485760 /dev/zero | tr '\0' x; echo END$((3+4))` until the client
  paints `END7`.
- **Server RSS and idle CPU:** `ps` RSS after the burst, and CPU time over a
  10 s idle window (ps resolution 10 ms, so 0.0 means below 0.1 %). Herdr's
  numbers cover herdr-core and its PTY holder, which also serve the person's
  other live terminals, so they are **not comparable**.
- **What is not measured:** painting in a GUI terminal. All three clients
  write to a PTY the bench reads, and no emulator renders.

## Results

Machine: Apple M4, 10 cores, darwin/arm64. Other agents' builds were loading
it, so the "light load" condition of the criterion was **not met**: the
1-minute load average was 3.4 to 6.9 on 10 cores.

| Run | Load 1/5/15 (aval start) | aval p50 / p95 ms | tmux p50 / p95 ms | Herdr p50 / p95 ms | aval p95 / tmux p95 |
| --- | --- | --- | --- | --- | --- |
| 1 | 6.94 10.04 10.64 | 0.096 / 0.168 | 0.043 / 0.145 | 0.067 / 0.168 | 1.16 |
| 2 | 4.65 8.73 10.10 | 0.091 / 0.154 | 0.038 / 0.091 | 0.120 / 0.226 | **1.69** |
| 3 | 3.46 7.58 9.56 | 0.112 / 0.155 | 0.036 / 0.097 | 0.067 / 0.164 | **1.60** |
| 4 | 4.91 5.66 8.14 | 0.104 / 0.167 | 0.038 / 0.098 | 0.066 / 0.177 | **1.70** |
| 5 | 3.96 5.29 7.82 | 0.127 / 0.228 | 0.043 / 0.128 | 0.058 / 0.122 | **1.78** |

| Target | 10 MB burst ms (runs 1-5) | Server RSS MiB | Idle CPU % |
| --- | --- | --- | --- |
| aval prototype | 445, 439, 445, 441, 431 | 11.7 to 13.2 | 0.0 |
| tmux 3.6a | 511, 466, 488, 457, 477 | 5.2 to 5.5 | 0.0 |
| Herdr (hc 0.1.23) | 435, 494, 440, 437, 435 | 29.3 to 35.8 (shared) | 0.1 to 0.2 (shared) |

All numbers come from the bench's JSON for runs 1 to 5, measured on
2026-12-07.

## Criterion, applied literally

| Condition | Result | Holds |
| --- | --- | --- |
| p95 key-to-echo at most 1.5 x tmux | 1.16 to 1.78; over 1.5 in 4 of 5 runs | **no** |
| p95 key-to-echo at most 16 ms | 0.15 to 0.23 ms | yes |
| PTY survives 100 of 100 disconnections | `TestSessionSurvives100Disconnections` passes | yes |
| OSC 7501 detected in 100 of 100 transitions | `TestSessionDetects100StateTransitions` passes | yes |
| Idle daemon CPU below 1 % (budget) | 0.0 % at 10 ms resolution | yes |
| No output loss in 10 MB bursts (budget) | the end marker always painted; byte count not checked | partly |

GO needs every condition. The first one fails, so the result is NO-GO.

## What the numbers say beyond the verdict

- The gap is 60 to 100 µs at p95: tmux's p50 is about 0.04 ms and the
  prototype's about 0.1 ms. Both are about 100 times under the 16 ms budget.
- The incumbent fails the same ratio. Herdr's p95 was over 1.5 times tmux's
  in 3 of 5 runs (1.16, 2.48, 1.69, 1.81, 0.95).
- One exploratory variant wrote output straight from the pump to the
  socket, skipping a goroutine handoff. It did not move p95 (0.154 and
  0.147 ms in 2 runs), and it was not kept.

## Open question for the owner

The ratio criterion measures noise at the 0.1 ms scale on a loaded machine.
If the owner wants a criterion that a person would feel (for example p95
under 16 ms and no worse than Herdr), that is a new decision with a date,
not a rewrite of this one.

## Amendment 2026-12-07, owner decision

The owner replaced the ratio criterion with an absolute one ("GO con
criterio absoluto"): at about 0.1 ms the ratio to tmux mostly measures
noise, and Herdr, the incumbent, fails it too. The NO-GO above stays as it
was recorded; this amendment supersedes it from this date.

| Condition | Result | Holds |
| --- | --- | --- |
| p95 key-to-echo under 2 ms | 0.154 to 0.228 ms in 5 of 5 runs | yes |
| PTY survives 100 of 100 disconnections | `TestSessionSurvives100Disconnections` passes | yes |
| OSC 7501 detected in 100 of 100 transitions | `TestSessionDetects100StateTransitions` passes | yes |

The numbers are the same 5 runs as above; nothing was measured again.

**GO.** `internal/term/pty` (ring, OSC 7501 parser, session), the
`creack/pty` dependency and the `ptybench` bench land in the main tree in
the PRs chained after this one. The reproduce commands above then work
from `main`, with no `git switch`. Two changes landed with the bench: tmux
runs on a socket inside the test's temporary directory (`-S`, not
`-L ptybench-<pid>`), so no socket file is left behind, and every helper the
bench re-executes runs with `-test.run=^$`, so a helper that loses its role
cannot start the bench again.

The OSC 7501 format above is **superseded: see the amendment below.**

## Amendment 2026-12-07: OSC 7501 verified against Claude Code (#234)

The format defined above was wrong. Claude Code 2.1.337 emits OSC 7501
itself (no Herdr hook is involved), and Herdr reads it. Captured in a PTY
with a client that answered the probe, one trivial prompt:

```text
ESC ] 7501 ; ?                                   BEL   (Claude Code asks if the terminal listens)
ESC ] 7501 ; state=idle:app=claude-code          BEL
ESC ] 7501 ; state=working:app=claude-code       BEL
ESC ] 7501 ; state=blocked:app=claude-code:kind=permission:msg=<base64> BEL
ESC ] 7501 ; state=clear                         BEL
```

The payload is `key=value` fields joined by `:`, ended by `BEL` (or `ESC \`).
`state` is `idle`, `working`, `done`, `blocked`, `error` or `clear`; the
optional fields are `app`, `id`, `kind` (`permission`, `question`, `auth`),
`progress`, `title` and `msg` (base64, up to 2048 bytes before encoding).
Claude Code only reports after the terminal answers its query with
`ESC ] 7501 ; ? : states=<list> : kinds=<list> ST`. The state list and the
extra fields come from Claude Code's own code and Herdr's strings; the
capture itself shows `idle`, `working`, `blocked` and `clear` (`done` and
`error` not observed). `internal/term/pty` now parses this format; the
capture, with user text replaced, is
`internal/term/pty/testdata/claude-code-2.1.337.osc7501`. `Session` answers the probe itself, once per query, with exactly Herdr's
reply, so a real Claude Code reports state to the core.
