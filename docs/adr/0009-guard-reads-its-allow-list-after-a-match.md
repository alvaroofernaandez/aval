# 0009. The guard reads its allow-list only after a rule matched

Status: accepted (2026-11-28)

## Context

`AGENTS.md` says hooks "never load config": they are hot paths with no config
read, no exec and no network. `aval hook guard` (issue #24) denies destructive
Bash commands in bypass mode, and it needs an escape hatch: an explicit
allow-list in the private overlay (`~/.config/aval/private/guard.allow`),
never in the public repository. Reading that file on every Bash call would
put a disk read on every command, for a list that is empty for nearly all of
them.

## Decision

The guard reads `guard.allow` only after a rule has matched. A command that
breaks no rule does no read at all, which is almost every command, so the
no-op path stays pure string work. The file is not the aval config: it is one
full command per line, matched against the whole normalised command, never a
prefix.

An unreadable allow-list leaves a matched command denied (the rule matched,
and an allow could not be proved). A panic is an internal error and lets the
command through, so a bug in the guard cannot freeze a session. The hook
starts nothing and uses no network.

## Rejected alternatives

- **Load the allow-list on every call.** Costs a stat and a read for every
  Bash command to serve the rare one that is denied.
- **Cache the allow-list in memory.** The hook is a new process per call; there
  is nothing to keep it in.
- **Put the allow-list in the public repo or the aval config.** The entries
  name private paths and hosts, and the config is a hot-path no-go.
- **Prefix or glob entries.** An entry such as `rm -rf /opt` would allow
  `rm -rf /opt/../etc`; exact commands are the only safe unit.

## Consequences

- `TestAllowListIsReadOnlyAfterARuleMatched` and
  `TestRunNeverTouchesTheDiskWhenNothingMatches` pin that the no-op path reads
  nothing.
- `aval budget` holds the guard hook to 10 ms, tighter than the generic 20 ms.
- `AGENTS.md` carries a dated amendment that points here.

## Amendments

### 2026-12-07

The guard also reads a layered policy (`guard.policy`, global and project),
loaded when a rule matched or a file reader needs the extra protected paths,
never for a command that is neither. `guard.allow` keeps this ADR's behaviour
unchanged. See [ADR 0012](0012-guard-policy-levels.md).

### 2026-12-27

The rule `heavy-job` checks that the watchdog's LaunchAgent exists before it
denies: one stat, only for a command that already is a full suite, a build or a
Gradle task. Without the LaunchAgent the rule never applies, so aval changes
nothing on a machine that did not ask for the queue. The hook reads neither
the memory nor the queue's lock.
