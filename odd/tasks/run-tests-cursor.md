# Run tests cursor (#463)

`Runner.Track` reads only what the agent appended to its transcripts since the
last event, instead of every transcript in full on each event.

One PR, branch `perf/run-tests-cursor`.

## Design

- `testScan` keeps, per transcript file, the offset read so far, the open Bash
  `go test` call ids, the last `Tests` and the file's identity (`os.SameFile`).
- A scan reads only complete lines from the offset; a partial last line is
  read again on the next scan.
- A file that shrank or is another file is read again from the start.
- The newest file (by mtime) with a result wins, as in `LastTests`.
  `LastTests` becomes a fresh `testScan`, so both give the same results.
- `Track` holds one `testScan` for the run.
- `read` counts the bytes a scan read; the tests use it.

## Tasks

- [x] **T1** `testScan` with the cursor, `LastTests` on it, `Track` uses one + tests

## Out of scope

Subagent transcripts in subfolders, runners other than `go test`.
