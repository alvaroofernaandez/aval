# Hub reads (#415, G8)

Core answers the read-only questions the aval-desktop hub asks, so the hub
parses no CLI text. Spec: issue #415. Additive within protocol v1, nothing
writes. Sources are funcs on `api.Options` (the `Usage` pattern), wired in
`cmd/aval`, because `internal/core/api` may not import `internal/agent/*`.

## Facts read before planning

- `guard.Levels(cwd, RunOptions) []RuleLevel` (`internal/agent/guard/explain.go`) already reads the layers as the hook does.
- `readRelayStatus(cmdIO)` (`cmd/aval/relay_status.go`) builds the `aval relay status --json` object.
- `doctor.Run(doctorOptions(repo, home))` is offline and read-only without `--fix`; `doctor.Result` JSON is `{id, status, message, fixable}`. `internal/core/doctor` is importable from `api`.
- `version`: `hello` already returns `build`; no new method (tell desktop).
- `notes`, `lessons.Load`, `backup.Store.List` are the sources of PR 2.

## Decisions

| We decided | Because | Instead of |
| --- | --- | --- |
| One `Hub` struct of funcs on `Options` | seven sources, one field, nil = empty result | Seven `Options` fields |
| `doctor.run` without `--fix` or `--security` | read-only, the hub's Resumen needs the base checks | A params object nobody asked for |
| No `version` method | `hello.build` answers it | A duplicate method |
| Two PRs: guard, secrets, relay, doctor; then notes, lessons, backups | the issue's 400-line split | One large PR |

## Tasks

- [x] **T1** (PR 1) `guard.levels`, `secrets.ls`, `relay.status`, `doctor.run`.
  - RED: `go test ./internal/core/api -run Hub`: `unknown method "guard.levels"`.
  - `secrets.ls` response bytes never hold a value (test with `A_KEY=hunter2`).
  - `relay.status` deep-equals `aval relay status --json` on a fixture HOME.
  - `guard.levels` reports a project `level secrets-push deny` as `deny`/`project` (a project policy only tightens, so the issue's `allow` example cannot show `project`).
- [x] **T2** (PR 2) `notes.ls`, `lessons.ls`, `backups.ls`, the `HubReadOnly` byte-identical test over all methods, the conformance case.
- [x] **T3** docs: `docs/core-protocol.md` lists the methods and says guard level, secret values and release are CLI-only; tell desktop the shapes.

## Follow-up: #454 (PR 3)

Facts read before T4:

- The update notice has no configured channel. `aval update --channel` defaults to `stable` per call and persists nothing; the cached notice follows the build's channel, `release.Channel(version)` (`stable`, `prerelease`, `dev`; `internal/core/update/notify.go` `endpointsFor`). So `channel` reports that, not the issue's `stable|main` hypothesis.
- `update.CachedWith(version, enabled)` reads the cache only. `update_check` comes from `resolveUI`, which reads config once per call: allowed, because core is not a hook. `settingsForCommand` does not work here, because it answers zero settings for `ctl`.
- `agentcfg.LoadSettings(path)` already parses hook groups with their matcher. Events come out sorted, because a decoded JSON object loses key order; groups and handlers stay in file order. So "file order" holds within an event, and the sources go in the order user, project, local.

- [x] **T4** (PR 3, #454) `update.check`, `hooks.ls`, `hello.started`.
  - RED: `go test ./internal/core/api -run 'Hub|Hello'`: `unknown method "update.check"`, and `hello` without `started`.
  - `update.LastCheck()` reads the `last-update-check` stamp; unit test with and without a stamp.
  - `cmd/aval`: `update.check` and `hooks.ls` join `TestHubReadOnlyLeavesHomeAndRepoByteIdentical`; `hooks.ls` fixture with user, project and local settings.
  - Docs: rows in `docs/core-protocol.md`, the `hello.started` field, and the conformance case.

## Out of scope

Writes of any kind, guard allow-list listing, change events, and everything in `[v0.9.0 · 10]`.
