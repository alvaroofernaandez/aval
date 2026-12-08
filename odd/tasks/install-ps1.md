# install.ps1: verified Windows installer (issue #60)

Why: Windows has no way to get the binary without Go or npm, and the usual `irm | iex` runs
unchecked code. `install.ps1` installs a pinned tag, checks SHA256SUMS before extracting, never uses `iex`.

Decisions:
- `install.ps1` is the one non-Go file (PowerShell is the only interpreter guaranteed on Windows). Every test is Go.
- Parameters: `-Version vX.Y.Z` (without it: latest stable is resolved, shown, and confirmed), `-Dir`
  (default `%LOCALAPPDATA%\aval\bin`), `-AddToPath` (explicit consent; otherwise it asks, and never changes
  PATH when non-interactive), `-Yes` (accept the resolved latest), `-BaseUrl` (test hook: https, or http only on loopback).
- The end-to-end test is a Go test that starts an httptest server serving a correct and a tampered release and
  runs the script with pwsh/powershell; skips with a reason when neither exists. A `windows-latest` CI job runs it.
- `.goreleaser.yaml`: `checksum.extra_files` lists install.ps1 in SHA256SUMS; `release.extra_files` attaches it.
  release.yml: attestation covers it; `verify` checks it is in SHA256SUMS.

## PR 1 (Part of #60): script, tests, Windows job
- [ ] T1 RED: tests/install_ps1_test.go static guard: file exists, no Invoke-Expression/iex, no admin, tag pattern, both archs, TLS, hash before Expand-Archive (AC-3, AC-4, AC-5)
- [ ] T2 GREEN: install.ps1
- [ ] T3 RED: e2e: correct release installs and `aval version` prints the tag (AC-1); tampered zip and tampered SHA256SUMS leave Dir empty (AC-2); PATH unchanged without consent (AC-4); budget (30 s total, 2 s hash)
- [ ] T4 ci.yml job `installer` on windows-latest

## PR 2 (Closes #60): release wiring and docs
- [ ] T5 RED: goreleaser lists/attaches install.ps1, release.yml verify checks it (AC-6)
- [ ] T6 RED: docs never recommend `irm | iex`, guide and releasing show download, read, run (AC-7)
- [ ] T7 GREEN: .goreleaser.yaml, release.yml, docs/guide.md, docs/releasing.md, README.md

Out: winget, scoop, signing, service install.
