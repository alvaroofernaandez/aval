# guard-secrets-policy: agents use secrets by name, never by value

Owner decision 2026-12-07: the guard and secrets become customizable by the
user (rules and permission levels), simple to use, and agents keep using
environment variables and secrets without ever seeing a value: in development,
in deploys (Dokploy or any provider) and when a new secret is needed.

Why: the guard's rules are hard-coded in Go and its only knob is an exact,
allow-only, global list (`~/.config/aval/private/guard.allow`, ADR 0009). An
agent can read values today through `aval secrets get --show`, `aval secrets
headers`, `aval secrets exec X -- printenv`, `printenv`, `echo $X`, interpreters
and unprotected credential files, and nothing scrubs command output.

## Design

- Policy layers: built-in base -> private global policy (tightens or relaxes)
  -> project policy under `.aval/` in git (only tightens, so a cloned repo can
  never weaken your protection).
- Levels per rule: deny, ask, allow.
- A project manifest maps variables to keychain names; `aval secrets exec`
  injects them and scrubs the injected values from output when it is not a TTY.
- Writing the policy and reading a value are for the person at a TTY only; the
  guard denies both from agent Bash.
- ADR 0012: the guard (and the auto-inject rewrite) read one private policy
  file per Bash call, under the 10 ms guard budget, enforced by a test. Measured
  today by `aval bench`: guard p95 6.6 to 10.6 ms.

## Tasks

Milestone v0.3.2 (id 14), issues 03 to 17, created 2026-12-07.

- [ ] G1 issues 03 to 17 in milestone 14 and roadmap #23 tracking
- [ ] G2 issue 03: ADR 0012, policy file with levels, `ask` output per agent,
      budget test, AGENTS.md amendment (PR 1)
- [ ] G3 issue 03: `aval guard list|protect|level|allow`, TTY-only writes,
      guard rule against agent writes (PR 2, chained on PR 1)
- [ ] Then, in order: 04 leaks, 05 manifest + import, 06 scrubbing,
      07 secret-file + secrets-push, 08 gen/capture/request, 09 auto-inject,
      10 scan, 11 why/allow --last, 12 presets, 13 environments, 14 hub view,
      15 agent lesson, 16 usage log, 17 Dokploy push (low priority).

Every code task: RED first, `go test ./...`, gofmt, vet, PR <= 400 lines or
chained, merge after green CI on three OS.

## Decisions taken

- Names, never values: the agent composes commands with names; aval resolves
  values at launch.
- The project layer only tightens.
- Rejected: the policy in hook arguments inside `settings.json` (no file read,
  but that file is public in the repo and would expose private paths).
- Rejected: regex scrubbing only; aval knows the exact values it injected.

## Out of scope

- Secrets that only exist in a provider dashboard reach aval once by hand
  (`aval secrets request` reduces it to one paste).
- A process that writes a value to a file and the agent reads that file is
  reduced, not eliminated.
- Sync across machines (#40).
