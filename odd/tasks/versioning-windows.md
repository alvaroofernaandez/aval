# Versioning and Windows

Roadmap issue: #34 "[M8.3] feat(windows)". T1 (versioning) is tracked by its
own branch; this file carries both so the two stay visible together.

Rule for T2: one cross-platform code path (filepath, os APIs) wherever
possible; an OS branch only inside one small helper with a test; Unix-only
features skip cleanly (runtime check plus a stated reason), never emulated.

## T2 - Windows support (branch feat/windows)
- [x] Installer copy mode is a first-class path: a destination still equal to
      the repo is "already installed" (no new backup), doctor accepts an
      untouched copy, uninstall removes only untouched copies
- [x] Atomic writes: `renameReplace` retries transient sharing violations on
      Windows (settings.json read by Claude Code while sync writes it)
- [x] `aval sync` writes exec-form hooks (`command` + `args`, no shell) and a
      forward-slash status-line command on Windows; doctor and budget
      understand the exec form
- [x] Unix-only commands (tmux, macos, reap-orphan-tests, kiri, docker) print
      "not supported on windows" and exit 1
- [x] Design gate understands native Windows paths; plan labels always use `/`
- [x] Tests: Unix-only suites skip via `testenv.SkipWindows` with a reason;
      HOME/USERPROFILE/LocalAppData are set together (`testenv`)
- [x] CI: `windows-latest` in the matrix (copy-mode install, no -race)
- [x] First green Windows CI run (PR #54, run 44942010434 on main)

## T3 - Windows remainder (issue #34, branches feat/windows-*)

Audit of main at b005d70 against the open acceptance criteria, then one chained
PR per row (each <= 400 changed lines, tests included). Windows-only tests are
proven by the windows-latest CI job only; locally they are cross-compiled
(`GOOS=windows go build ./... && GOOS=windows go vet ./...`).

Audit: AC-1 and AC-6 are done (T2). AC-2 not met (no Windows PTY, no contract
suite, `Session` has no resize). AC-3 partial (config path and rateguard use
%APPDATA%; cache, state and private dirs still `~/.cache`, `~/.local/state`,
`~/.config/aval/private`). AC-4 partial (probe and copy mode exist, no
warning that says why). AC-5 partial (doctor runs; it warns about Homebrew
and zsh tools that do not exist on Windows). Startup budget has no gate.

- [x] T3.1 `feat(pty)`: a `Pty` seam under `Session` (Unix backend on
      creack/pty), `Session.Resize`, and a contract suite (start, I/O, resize,
      close) that runs against every backend. RED: Resize does nothing.
- [ ] T3.2 `feat(pty)`: ConPTY backend over `golang.org/x/sys/windows`
      (`CreatePseudoConsole`, no new dependency), the same contract suite on
      windows-latest, a creation benchmark (budget 50 ms, `ptybench` tag).
- [ ] T3.3 `feat(appdirs)`: one leaf resolving config, cache and state per
      system (table test: darwin, linux, windows, XDG overrides); ADR 0002
      amendment; adopt it where paths are hand-built (cache, state, private).
- [ ] T3.4 `feat(install)`: when Windows has no symlink privilege the install
      says why (Developer Mode or elevation) and that it uses managed copies;
      tested with a simulated probe; symlink stays the default where it works.
- [ ] T3.5 `feat(doctor)`: the deps check skips tools with no Windows version
      (Homebrew share plugins, zsh, tmux); doctor test with a Windows profile.
- [ ] T3.6 `test`: startup budget gate (< 100 ms, non-PTY command) running on
      every OS in CI.

Out of scope: MSI, Windows-specific shells, tools with no Windows version.
