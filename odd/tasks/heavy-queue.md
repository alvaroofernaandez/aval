# heavy-queue: one heavy job at a time, and a memory watchdog

Branch `feat/heavy-queue`. Owner request, 2026-12-27.

## Facts

- 2026-12-27, 20:29 and 20:49: macOS killed WindowServer on a 16 GB Mac. The second report shows 10
  `node` processes of ~2 GB, 5 `java` (~7 GB) and one `next dev` (~3 GB), started by three agents.
- The heavy commands ran inside scripts, so a rule that reads command text cannot see them all.
- `reap-orphan-tests` runs every 300 s and only ends orphans. The second crash took about 5 minutes.
- jest ignores `VITEST_MAX_WORKERS`; turbo's `--concurrency` does not limit workers per task.

## Behaviour

| Piece | What it does |
| --- | --- |
| `aval heavy run [--] <cmd>` | Waits for its turn (one lock per user), runs the command at low priority with worker caps in its environment, returns its exit code. A nested call runs directly. |
| `aval heavy watch [--once] [--dry-run]` | Every 3 s reads free memory and the size of build and test processes. Over a limit it ends the heaviest build or test tree, then waits 10 s. |
| `aval heavy status` | Who holds the queue, free memory, the limits, the last thing the watchdog ended. |
| `aval heavy install` | Writes and loads the LaunchAgent `dev.aval.heavy-watch` (KeepAlive). |
| guard rule `heavy-job` | With that LaunchAgent installed, denies a full suite, build or Gradle task outside the queue and names the command to use. |

- Limits: build and test processes over 40 % of the RAM, or less than 20 % of memory available.
- Only trees whose command line names a known build or test tool are ended. Browsers, agents, Herdr,
  MCP servers and containers never match.
- A single test file, dev servers and `gradlew --stop` pass the guard: a server would hold the queue
  for ever. The watchdog still counts dev servers.
- `aval heavy run -- X` is unwrapped by the guard, so every other rule still reads X.
- Without the LaunchAgent the rule never applies: nothing changes for other machines.

## Tasks

- [x] **Q1 queue and watchdog**: `internal/devops/heavy` (lock, run, select, watch, LaunchAgent).
- [x] **Q2 command**: `aval heavy`, usage, i18n, docs, messages.
- [x] **Q3 guard**: rule `heavy-job`, unwrap `aval heavy run`, ADR 0009 amendment.
- [ ] **Q4 proof**: full tests, install on this Mac, a real over-limit tree ended, a real queue of two.

## Not in scope

- Containers inside the Kiri VM (its own limit is 8 GB).
- Limits on Linux and Windows: the watchdog reads macOS memory counters.
