# Dependency budget

Every direct dependency is future maintenance: updates, security advisories and breakage. This page is where admitting one is decided. Each row says why the dependency exists and what was rejected instead.

`tests/dependencies_test.go` compares these tables with `go.mod` (through the imports of every `.go` file, tests included), `npm/cli/package.json` and `config/opencode/package.json`. It fails when a direct dependency has no row, when a row outlives its dependency, or when a row has no reason. It also fails when `go.mod` marks a directly imported module `// indirect`; `go mod tidy` fixes that.

To add a dependency, add its row with its reason in the same PR. Indirect Go modules are not listed: they come with a direct one.

## Go module

| Dependency | Version | Reason | Instead of |
| :-- | :-- | :-- | :-- |
| `github.com/charmbracelet/bubbletea` | v1.3.10 | The event loop and model-update-view cycle of the hub (`internal/ui`). | A hand-written raw-mode loop, which would reimplement input decoding and resize handling. |
| `github.com/charmbracelet/lipgloss` | v1.1.0 | Styling, borders and width-aware layout of every hub screen. | Raw ANSI escapes, which break on wide characters and themes. |
| `github.com/muesli/termenv` | v0.16.0 | The colour profile (true colour, 256, 16, none) that `internal/ui/caps` detects and the themes degrade to. | Reading `COLORTERM` and `TERM` by hand, which misses the common terminals' quirks. |
| `github.com/charmbracelet/x/term` | v0.2.2 | `IsTerminal` and `GetSize` in `cmd/aval`, to decide between the hub and plain output and to size the hub. | `golang.org/x/term`, an equivalent module; this one already comes with bubbletea. |
| `github.com/creack/pty` | v1.1.24 | Opens a PTY and starts a program on it with a controlling terminal, for the persistent sessions in `internal/term/pty` (darwin and linux). | Raw `openpty` ioctls through `golang.org/x/sys/unix`, which differ per OS and would reimplement this module. |
| `github.com/Microsoft/go-winio` | v0.6.4 | The Windows named-pipe transport of the core (`internal/core/api/listen_windows.go`): `ListenPipe` with an SDDL security descriptor (current user only) and remote clients rejected, and `DialPipe` for clients. | Overlapped pipe I/O written on `golang.org/x/sys/windows`: x/sys has the raw calls (`CreateNamedPipe`, `ConnectNamedPipe`) but no `net.Listener`/`net.Conn`, deadlines or cancellation, which would be a few hundred lines of Win32 I/O to own. |
| `golang.org/x/sys` | v0.51.0 | The Windows ConPTY backend of `internal/term/pty` (`CreatePseudoConsole`, `CreateProcess` with the pseudo console attribute). It was already in the build graph through `creack/pty`; this makes it direct. | A third-party ConPTY library, which would add a module for a thin API wrapper. |
| `modernc.org/sqlite` | v1.64.0 | The own store behind `aval memory` (`internal/agent/memory`): SQLite with FTS5, pure Go so GoReleaser keeps `CGO_ENABLED=0` for darwin, linux and windows; a whole call takes about 15 ms where the Engram CLI takes 231 ms (ADR 0015). Costs 3.8 MB of binary. Needs Go 1.26 and, through `modernc.org/libc` v1.80, loads `/etc/services` lazily instead of in an `init()` that cost 3 ms in every process on darwin. | `github.com/mattn/go-sqlite3`, which needs cgo; shelling out to the `sqlite3` CLI, which is not installed everywhere. |
| `github.com/mattn/go-runewidth` | v0.0.19 | Test only: `internal/ui/screen_hub_v2_test.go` checks that the hub uses no ambiguous-width or wide characters. | A hand-made width table, which would drift from what lipgloss measures. |

## npm package (npm/cli)

The npm wrapper has no third-party dependencies and uses only Node's standard library. At publish time `npm/build.mjs` adds aval's own per-platform binary packages as `optionalDependencies`; they are not in the source `package.json`, so they are not listed here.

## OpenCode plugins (config/opencode)

| Dependency | Version | Reason | Instead of |
| :-- | :-- | :-- | :-- |
| `@opencode-ai/plugin` | 1.2.20 | The `Plugin` type that `plugin/terax-hooks.ts` is written against. | Untyped plugins, which would break silently when the OpenCode API changes. |
