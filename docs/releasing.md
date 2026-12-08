# How to publish a release

aval uses [SemVer](https://semver.org): `vX.Y.Z` for stable releases and `vX.Y.Z-rc.N` / `vX.Y.Z-beta.N`
for prereleases. A release is an **annotated tag** on `main`; pushing it makes `release.yml` do
the rest. A summarised history is in [CHANGELOG.md](../CHANGELOG.md); the full notes of each
release are written by hand in [docs/releases/](releases/) in English and Spanish, and the workflow
sets the GitHub release body from them, followed by GoReleaser's generated commit list.

## Release notes

Before cutting, write `docs/releases/vX.Y.Z.md` (English) and `docs/releases/vX.Y.Z.es.md` (Spanish;
a prerelease `vX.Y.Z-rc.N` uses the base version's files), and give the `CHANGELOG.md` section
`## vX.Y.Z-rc.N (date)` a line linking both. `tests/release_notes_test.go` fails if a section from
v0.2.0 on lacks either link or file. Every number in the notes is measured from the repo.

The notes must be in the tagged commit: `release.yml` builds the GitHub release body from them, so
write them before cutting the rc (a promoted stable reuses the rc's files).

### The release body

Nothing is edited by hand. `aval release notes <tag> [--commits <file>]` prints the body, and the
workflow runs it twice:

1. **`preflight`**, without commits: a tag whose `docs/releases/vX.Y.Z.md` or `.es.md` is missing, or
   whose Mermaid diagram has no table, fails here, before anything publishes.
2. **`publish`**, right after GoReleaser creates the release: it saves GoReleaser's generated list,
   builds the body and sets it with `gh release edit --notes-file`. `.goreleaser.yaml` uses
   `release.mode: replace`, so a re-run starts from a fresh list instead of nesting the old body.

The body is the English notes, the Spanish notes, then the generated list inside
`<details><summary>All commits · Todos los commits</summary>` so the notes lead. The builder
(`release.Body`, `internal/release/notes.go`) also:

- rewrites every repo-relative link and image, resolved against `docs/releases/`, to an absolute URL
  pinned to the tag: `https://github.com/alvaroofernaandez/aval/blob/<tag>/<path>` for links and
  `https://raw.githubusercontent.com/alvaroofernaandez/aval/<tag>/<path>` for images (code fences stay
  as they are);
- replaces each Mermaid diagram with the table written right after it, because a release body does
  not render Mermaid (checked on v0.2.0-rc.1: the page shows a code block). In the notes, put the
  table in a comment under the fence; it is invisible in the repo and the diagram stays:

  ````md
  ```mermaid
  flowchart LR
    A[Edit] --> B[Format]
  ```
  <!-- release-body-table
  | 1 | 2 |
  | :-- | :-- |
  | Edit | Format |
  -->
  ````

  A diagram without its table fails the build; `tests/release_notes_test.go` finds it in the PR;
- for `-rc.N` and `-beta.N` tags, takes the base version's notes and changes the heading to the tag,
  the `stable` label to `prerelease`, and the first `> [!NOTE]` to a prerelease note in each language.

To preview a body: `aval release notes v0.3.0 > /tmp/body.md` (from the repository root).

## The flow (3 commands)

```sh
aval release status    # latest tag, unpublished commits, suggested version
aval release rc        # tag v0.2.0-rc.1 (the next rc adds 1)
aval release promote   # the rc becomes v0.2.0, on the same commit
```

Each cutting command (`rc`, `beta`, `patch`, `minor`, `major`, `promote`):

1. checks: clean tree, `main` branch, up to date with `origin/main`, `go test ./...` and green CI on
   `HEAD` (the latter only if `gh` is available);
2. shows the version, the commits and the grouped notes (Breaking, Features, Fixes, Performance;
   `docs`, `test`, `ci` and `chore` do not appear);
3. asks `y/N` (`--yes` skips it; `--dry-run` only shows and touches nothing);
4. creates the annotated tag and pushes it with `git push origin <tag>`;
5. prints the workflow URL and what happens next: only the first stable release of a breaking line
   (`v0.3.0` before 1.0, `v1.0.0`, `v2.0.0`) waits for **approval of the `release` environment** (only
   the owner can do it); everything else publishes on its own.

### Which releases need approval

| Tag | Environment | Approval |
| :-- | :-- | :-- |
| `-rc.N`, `-beta.N` of any version | `release-patch` | none: it publishes on its own |
| A patch, or a minor from 1.0 on, whose line is released (`v0.2.5` with `v0.2.0`; `v1.3.0` with `v1.0.0`) | `release-patch` | none |
| The first stable release of a breaking line: `v0.Y.0` before 1.0, `vX.0.0` (including `v1.0.0`) | `release` | the owner |
| A stable tag whose line is not released yet (`v0.3.1` without `v0.3.0`, `v2.1.0` without `v2.0.0`) | `release` | the owner (a tag cannot skip the line's approval) |

The rule is `release.Environment` (`internal/release/env.go`); the preflight job runs it with
`aval release environment <tag>` and both publishing jobs use its answer. Every other check still
applies: an annotated tag, on `main`, with `ci.yml` green on that commit.

> **Amendment, 2026-11-23.** Until this date every release waited for the owner's approval. The owner
> decided that stable patches publish without it, and only minor, major and prerelease tags wait.

> **Amendment, 2026-11-23 (later).** The owner decided that prereleases (rc and beta) and minors after
> 1.0 also publish without approval. Only the first stable release of a breaking line waits: a new
> minor before 1.0 (`v0.2.0` to `v0.3.0`) or a new major (`v1.x` to `v2.0.0`).

Shortcuts: `aval release patch|minor|major` publishes a stable release without going through an rc.

### Which version comes out

Before 1.0: `feat` and a breaking change (`!` or `BREAKING CHANGE:`) bump the minor;
`fix` and `perf` bump the patch. From 1.0 it is standard SemVer. `docs`, `test`, `ci` and `chore` do not
justify a version: if that is all there is, `aval release` says there is nothing to publish.

`promote` only tags the rc's commit, so the stable binary is the one you already tested.
It checks the rc, not `HEAD`: the rc commit must be an ancestor of `origin/main` (otherwise it refuses),
and the branch and up-to-date checks are skipped. CI must be green on the rc commit.
If `main` has moved on since the rc, promote still tags the rc and lists the commits the stable
will not contain. When one of them changes shipped code (anything outside `docs/`, `tests/`,
`odd/`, `.claude/` and `*.md`), it warns and suggests a new rc; the decision is yours.

The notes and the `CHANGELOG.md` section written after the rc are not in the promoted tag, and the
release body is built from the tag's files, so write them before the rc (the stable's preflight
fails without them).

## What each job does

| Job | Permissions | Checks / does |
| :--- | :--- | :--- |
| `preflight` | read-only | the tag has the form `vX.Y.Z[-rc.N\|-beta.N]`, is annotated and is on `origin/main`; `ci.yml` finished successfully on that commit; the release notes build (`aval release notes`); `goreleaser check` and a `release --snapshot` build all 6 targets |
| `publish` | `contents: write`, `id-token`, `attestations`; **`release` environment** | GoReleaser builds, creates the release (a prerelease if it contains `-`) and uploads archives + `SHA256SUMS`, and for a stable tag commits the cask to the Homebrew tap; `gh release edit` sets the full body; provenance attestation on each archive |
| `verify` | read-only | downloads what was published: `sha256sum -c SHA256SUMS`, `gh attestation verify` on each archive, that the binary prints the tag's version, and (stable only) that the tap's `Casks/aval.rb` has the release version and the SHA256 of the four macOS and Linux archives |
| `npm` | the environment preflight picks, `id-token` | reuses the same already-verified binaries; publishes under the dist-tag `aval release npm-tag` picks: `latest` for the newest stable, `next` for a prerelease newer than every tag, else `superseded`, which it removes right after, so an older release published late (an rc approved out of order, a re-run) never moves `latest` or `next` back |

Commits on `main` only run `ci.yml`; they never publish.

## Trying an rc

```sh
npx @alvaroofernaandez/aval@next version     # from npm
gh release download v0.2.0-rc.1 -R alvaroofernaandez/aval --pattern '*linux_amd64*'
```

Stable builds notify about news on `latest`; prerelease builds, on `next` (and on
`latest`, to learn that their stable release is out). A development build (`dev`) never notifies.
`AVAL_NO_UPDATE_CHECK=1` disables it.

## Verifying what you download

```sh
gh release download v0.2.0 -R alvaroofernaandez/aval
sha256sum -c SHA256SUMS --ignore-missing          # macOS: shasum -a 256 -c SHA256SUMS --ignore-missing
gh attestation verify aval_0.2.0_linux_amd64.tar.gz --repo alvaroofernaandez/aval
tar -xzf aval_0.2.0_linux_amd64.tar.gz && ./aval version
```

### The Windows installer

Every release also carries `install.ps1` (`extra_files` in `.goreleaser.yaml`), listed in `SHA256SUMS` and covered by the
provenance attestation; `verify` fails when `SHA256SUMS` does not list it. Users download it, read it and run it with
a pinned tag, never through `irm | iex`:

```powershell
gh release download v0.2.0 -R alvaroofernaandez/aval --pattern install.ps1 --pattern SHA256SUMS
gh attestation verify install.ps1 --repo alvaroofernaandez/aval
.\install.ps1 -Version v0.2.0
```

The `installer` job of `ci.yml` runs it on `windows-latest` against a Go test server. `guide.md` has the options.

## If something fails

- **The tag is wrong and nothing has been approved yet:** `git push origin :refs/tags/<tag>` and `git tag -d <tag>`.
- **`verify` or `npm` failed:** re-run the workflow from Actions (*Run workflow* with the tag);
  the asset upload replaces existing ones and `npm` skips what is already published.
- **Upgrading GoReleaser:** change `GORELEASER_VERSION` and `GORELEASER_SHA256` in `release.yml` (the hash
  is in the `checksums.txt` of its release, line `goreleaser_Linux_x86_64.tar.gz`) and test with
  `goreleaser release --snapshot --clean --skip=publish`.

## Homebrew tap

```sh
brew install --cask alvaroofernaandez/tap/aval
```

GoReleaser commits `Casks/aval.rb` to the public repository
[`alvaroofernaandez/homebrew-tap`](https://github.com/alvaroofernaandez/homebrew-tap) with the URL and
SHA256 of every archive of a stable release. A prerelease (`-rc.N`, `-beta.N`) never touches the tap
(`skip_upload: auto` in `.goreleaser.yaml`). It is a **cask**, not a formula: GoReleaser deprecated
`brews` in v2.10 and sends precompiled binaries to `homebrew_casks`
([docs](https://goreleaser.com/customization/publish/homebrew_casks)). The binary is not notarized, so the
cask removes the quarantine flag after installing. A cask has no `brew test`; `verify` is what checks the
tap.

The token that writes to the tap is the most valuable secret of the pipeline, so it is read in one place:
`HOMEBREW_TAP_TOKEN`, a secret of the `release` and `release-patch` environments, read by the
`goreleaser release --clean` step of `publish` and nothing else. `tests/homebrew_tap_test.go` fails if any other job or workflow
mentions it, or if a secret is read at workflow level.

### Create the token

1. On GitHub: *Settings, Developer settings, Fine-grained personal access tokens, Generate new token*.
2. Resource owner `alvaroofernaandez`; *Only select repositories* = `homebrew-tap` and nothing else.
3. Repository permissions: *Contents: Read and write*. Leave everything else at *No access*. Set an
   expiry of at most one year and put the renewal in your calendar.
4. In the aval repository, add it as an environment secret named `HOMEBREW_TAP_TOKEN` to both
   `release` and `release-patch` (*Settings, Environments, Add environment secret*). Not a repository
   or organization secret. From the clipboard, without printing it:
   `pbpaste | gh secret set HOMEBREW_TAP_TOKEN --env release` (then `--env release-patch`).

Stable patches publish from `release-patch`, which has no approval, so they update the tap too
(decided 2026-12-07). The cost: any `v*` patch tag pushed can write to the tap without the owner
approving it.

### Rotate or revoke

Generate a new token as above, replace the secret in both environments, then delete the old token in
*Developer settings*. To revoke without a replacement, delete the token and the secret: the next
stable release fails in `publish` at the tap step, after the GitHub release exists, so re-run it
once the secret is back.

## One-time requirements

A `release` environment with owner approval and a `release-patch` environment without it, both
limited to `v*` tags and both holding the `NPM_TOKEN` secret (an automation token with publish
permission on `@alvaroofernaandez`). Both also hold `HOMEBREW_TAP_TOKEN` (see
[Homebrew tap](#homebrew-tap)), and the public `homebrew-tap` repository must exist. The moving `latest` tag and its "Latest build"
release from before this system were deleted when v0.1.0 shipped.
