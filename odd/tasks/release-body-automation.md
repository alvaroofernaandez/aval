# Release body automation

Why: v0.3.0-rc.10, v0.3.0-rc.11 and v0.3.0 shipped with only GoReleaser's raw commit list
because the manual `gh release edit` step in docs/releasing.md was skipped. The workflow
must build the full body itself and refuse to publish without the notes.

Decisions (owner approved the change):
- The builder is pure Go in `internal/release` (`Body`), printed by `aval release notes <tag>`.
- Mermaid has no generic table form, so each diagram in the notes carries its table in a
  `<!-- release-body-table ... -->` comment right after the fence; the builder swaps them
  and fails on a diagram without one.
- release.yml: preflight runs the command without commits (fails when a notes file or a
  table is missing, before anything publishes); publish reads GoReleaser's list and runs
  `gh release edit` with the built body. Chosen over GoReleaser header/footer, which
  template-expands the notes and cannot be tested here.
- A prerelease takes the base version's notes: heading `# <tag>`, label `prerelease`,
  and its own NOTE callout (English and Spanish).

## T1 internal/release.Body
- [x] RED: TestBodyStable pins order (EN, ES, details), link/image rewrite, mermaid tables
- [x] RED: prerelease heading, label and NOTE; missing table error; bad tag error
- [x] GREEN: notes.go

## T2 aval release notes <tag> [--commits file]
- [x] RED: cmd test: prints the body; missing notes file is ErrNoNotes; usage on bad args
- [x] GREEN: runRelease case "notes"; usage text, core_usage, `aval dev docs` regenerates docs/cli.md

## T3 data and workflow
- [x] tables in docs/releases/v0.3.0{,.es}.md (copied from the hand-fixed rc.9 body)
- [x] RED: tests/workflows_test.go: preflight runs `release notes`, publish runs `gh release edit`
- [x] GREEN: release.yml
- [x] golden: output for v0.3.0 equals the hand-fixed body (checked once, by hand)

## T4 docs
- [x] docs/releasing.md, aval-release and aval-release-notes skills; `aval dev check`, PR, merge on green
