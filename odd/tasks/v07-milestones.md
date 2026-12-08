# Milestones v0.7.0 (Distribution) and v0.7.1 (Local observability)

Why: the owner asked on 2026-12-08 to carry both milestones through. Triage of the 14 open
issues (2026-12-08) found every one of them unimplemented or partial; the scope below is what
each issue's acceptance criteria still need.

Decisions:
- One branch and one PR per issue (chained PRs when an issue passes ~400 changed lines), each
  implemented by a sub-agent in its own worktree off `origin/main`. A PR links `Closes #N`;
  milestones stay on issues only. A PR merges once CI is green, then the branch and the
  worktree are removed.
- `CHANGELOG.md` and release notes are not touched per PR: the release writes them.
- `cmd/aval/cli_docs.go`, `docs/cli.md` and the command table are shared by most issues: waves
  run in parallel, merges run one at a time, and each PR rebases on `main` before it merges.
- #49: the lesson body limit follows the issue (1200 characters); `MaxBody` (600 bytes) is
  raised and counted in runes, with a test.
- #51: profiles `minimal` (core harness only), `web` and `go` (core plus their toolchains), from
  the groups `install.manifest` already declares.
- #33: the SHA256 check is always on. Attestation runs through `gh attestation verify`; with no
  `gh`, the update aborts unless `--skip-attestation` is passed (fail closed, explicit escape).
- #60: `install.ps1` is the exception to "Go only" the issue already agrees; its tests are Go.
- #221: #13 is closed, so the `status:blocked` label goes.
- Out of scope: #217 (blocked by aval-desktop#7, still open); the #74 quality pilot (~40M tokens
  of live runs, needs the owner's go-ahead and budget).

## Wave 1 (parallel, independent packages)
- [ ] #31 `aval bench`: zsh, doctor, sync targets; every hook auto-registered; unknown group errors
- [ ] #49 `aval lesson add|test|list`: `Validate`, `Test`, 1200-character limit, `--force`, `$EDITOR`
- [ ] #51 install profiles: `[profile.<id>]`, parser rules, `--profile`, `aval profiles`, TUI parity test
- [ ] #50 `aval bugreport`: allow-listed, redacted `tar.gz`, `--preview`, `--no-logs`
- [ ] #28 `aval insights`: streaming reader, six extractors, ranking, redaction, golden and privacy tests

## Wave 2 (after #28 and #49)
- [ ] #30 `aval history`: incremental index, fuzzy search, reuses the #28 reader
- [ ] #48 `aval insights --propose|--apply`: lesson drafts and a patch, validated with #49
- [ ] #221 usage over the core protocol: method, conformance row, `n/a`, parity with `aval usage --json`

## Wave 3 (relay)
- [ ] #71 relay metrics with trigger, estimator calibration, doctor drift, opt-in note (`relay.note` off)
- [ ] #74 `aval relay simulate`: replay, cache model, bootstrap interval, sweep, pilot protocol doc

## Wave 4 (distribution, Windows)
- [ ] #33 `aval update --channel|--check|--rollback`: verified download, backup, doctor-gated restore
- [ ] #60 `install.ps1`: pinned tag, `SHA256SUMS`, no `iex`; Go static tests; `windows-latest` job
- [ ] #34 Windows: `Pty` interface with a shared contract suite, ConPTY, named-pipe `ctl serve`

Verification: each PR runs its focused package, then `go test ./...`, `go vet ./...`,
`gofmt -l .` and `go test ./tests/ -run Architecture`; CI runs ubuntu, macOS and Windows.

Not verifiable here (the issue stays open with an owner-only checklist, as #65 did): #74 pilot
results; #71 note speed-up and cache behaviour on a live agent; #221 non-Claude source rows
checked live; #34 and #60 timing budgets on the Windows runner beyond what CI measures.
