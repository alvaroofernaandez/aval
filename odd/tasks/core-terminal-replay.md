# core-terminal-replay: byte replay and a lossless stream for client emulators

Issue: #218 (v0.5.0 · 09). Closes #218. Milestone v0.5.0 · core for aval desktop.
Builds on #13 (`internal/core/api`, the event stream) and #12 (the bounded tail).

Why: the terminal emulator runs in the client (owner decision 2026-12-07). The
client must rebuild the screen on attach and never lose bytes, which the
`terminal.gap` marker of #13 cannot give it.

## Behaviour

- **Sequence.** Each terminal counts the bytes it has printed. `terminal.output`
  carries `seq`, the offset of its first byte; the next event of the terminal
  starts at `seq + len(data)`. A client detects any hole by that sum.
- **Replay on attach.** `subscribe` takes `"replay": true`. For each terminal it
  wants, core first sends the last `ReplayMax` bytes as `terminal.output` chunks
  (a terminal restored from disk serves its saved tail), then the live output,
  with no gap and no duplicate.
- **Lossless backpressure: resync.** A replay subscriber's full queue never turns
  output into `terminal.gap`. The dropped outputs become a marker; when it is
  written core sends `terminal.resync` (`terminal`, `seq`) followed by the
  replay buffer as `terminal.output` chunks starting at `seq`. The client resets
  its emulator at `terminal.resync`. Queued outputs the buffer already covers
  are skipped by their `seq`.
- **Why not block the PTY reader.** One stalled client would stall the agent and
  every other client; #13 guarantees a client that never reads never slows core.
  Both are measured in the PR.
- **Compatibility.** Additive within protocol version 1: a subscriber without
  `replay` behaves as before (`terminal.gap`); `seq` is a new field.
- **Bound.** `Options.ReplayMax`, bytes, default measured by a benchmark
  against the 50 ms bound.

## Plan (TDD, one test first each)

1. Queue: lossless mode turns a drop into a resync marker, merged.
2. `seq` on output events and a per-terminal stream that outlives the process.
3. Attach test: replay then live, contiguous seq (RED: replay missing).
4. Slow client, `yes` for 10 s, no hole without a resync (deterministic: a
   reader blocked on a channel, no sleeps).
5. Benchmark of the replay and of both backpressure options.
6. Doc (`docs/core-protocol.md`), client helper, CHANGELOG line.
