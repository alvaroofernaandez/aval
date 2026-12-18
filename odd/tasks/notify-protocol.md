# Notify settings over the protocol (#417)

A client reads and replaces `notify.toml` (sounds, do-not-disturb hours) with
`notify.get` and `notify.set`; the running core uses the new settings for the
next transition. Spec: issue #417. Additive within protocol v1. Unblocks
aval-desktop#5 and the hub settings.

## Facts read before planning

- `serveCore` (`cmd/aval/ctl_serve_unix.go`) loads the file once with `loadNotifyConfig` and builds `api.Options.Notify` as an `*agentstate.Dispatcher` with `Config: cfg`.
- `Dispatcher.Transition` reads `d.Config` without a lock and again inside its goroutine (`d.Config.Sound`).
- `Config` keeps the DND window in unexported fields; `Config.set(key, tomlLiteral)` holds every validator and returns a `*KeyError` naming the key.
- `backup.WriteFileAtomic(path, data, perm)` writes beside the target and renames it over, keeping an existing file's mode. The template is not in `install.manifest`, so nothing installs it with a mode: a new file gets `0600`.

## Decisions

| We decided | Because | Instead of |
| --- | --- | --- |
| `notify.get` answers the dispatcher's live config | that is what notifies; a hand edit applies at the next start (out of scope) | Re-reading the file per call |
| `agentstate.NewConfig(...)` runs `set` on each key | one validator, the same `KeyError.Key` as the file | Building TOML text in `api` to parse it |
| `Options.NotifyPath` + `Options.NotifySave func(Config) error` | file I/O stays in `cmd/aval`; get needs only the path | A get func that re-reads the file |
| `Dispatcher.SetConfig` behind a `sync.RWMutex`, the goroutine uses a copy | `-race` clean, `Config` field kept for construction | An atomic pointer and a changed constructor |
| A server mutex around save + swap | two concurrent sets keep the file and memory in the same order | Two independent steps |
| `backup.WriteFileAtomic` | already atomic and mode-preserving | A new helper |

## Tasks

- [x] **T1** `agentstate`: `Config.DND()`, `NewConfig`, `Format`, `Dispatcher.SetConfig`.
  - RED: round trip `ParseConfig(Format(c)) == c` (sound on/off, custom names, no DND, DND past midnight); `NewConfig` with `blocked "../x"` is a `*KeyError` with `Key "sound.blocked"`; `SetConfig` during `Transition` under `-race`.
- [x] **T2** `api`: `notify.get`, `notify.set`, `Options.NotifyPath`, `Options.NotifySave`.
  - RED: `unknown method "notify.get"`. Set then get round trip; bad name is `bad_request` naming `sound.blocked` and `NotifySave` is not called; after set with sound on, a fake `Sounder` plays for the next `blocked`, after sound off it does not.
- [x] **T3** `cmd/aval`: `saveNotifyConfig` (atomic, `0600`), wired in `serveCore`.
  - RED: save then `loadNotifyConfig` returns the same config (restart test); a refused save leaves the file byte-identical.
- [x] **T4** docs: `docs/core-protocol.md` documents both methods and drops "read once at start"; `config/aval/notify.toml` header says the protocol may rewrite it and comments are not kept then.

One PR, commit per task.

## Verify

- `go test -race -count=1 ./internal/core/agentstate/... ./internal/core/api/...`
- `go test ./cmd/aval -run Notify`, `go test ./tests/ -run 'Architecture|Docs'`, `go vet ./...`, `gofmt -l .`
