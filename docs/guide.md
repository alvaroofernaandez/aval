<div align="center">

# aval: the complete guide

<sub><a href="../README.md">← back to the README</a></sub>

The harness from the inside: a single Go binary that installs, syncs and verifies the
configuration of **Claude Code** and **OpenCode** plus a terminal environment (**tmux**, **yazi**, **Ghostty**).<br/>
Every piece is documented and all of the project's own logic is covered by tests.

<br/>

**[⚡ Installation](#-installation)** ·
**[⌨️ Commands](#️-commands)** ·
**[🗺️ Map](#️-repository-map)** ·
**[📊 Status bar](#-status-bar)** ·
**[📂 Sidebar](#-file-sidebar)** ·
**[🤖 Agents](#-agents)** ·
**[🔐 Secrets](#-secrets)** ·
**[🧪 Tests](#-tests)**

</div>

---

## 🎯 At a glance

<div align="center">
<img src="assets/environment.png" alt="tmux with the yazi sidebar open next to the work pane, and the status bar showing CPU, GPU, RAM, time and date" width="100%">
</div>

<br/>

On the left, the **yazi** tree; on the right, your shell. At the top, the bar with
CPU · GPU · RAM · time · date, and the **`[FILES]`** button, which is clickable.
**The tree follows your directory**: switch with `cd` or `z` and the pane moves on its own.

| I want to… | Press |
| :--- | :--- |
| 📂 Open or close the tree | `Alt+t` · `prefix`+`e` · click **`[FILES]`** |
| 📄 Open a file | `Enter` on it (opens in a new window) |
| ❌ Close that file | `Ctrl+X` · `Alt+w` · `prefix`+`k` |
| 🪟 Floating scratch pane | `Alt+g` |
| ↔️ Move between splits | `Cmd+Alt+H/J/K/L` · `Cmd+[` · `Cmd+]` |

---

## ⚡ Installation

Four ways to get the binary; everything else is the same.

| Route | Command |
| :--- | :--- |
| Go | `go install github.com/alvaroofernaandez/aval/cmd/aval@latest` |
| npm | `npx @alvaroofernaandez/aval install` (or `npm i -g @alvaroofernaandez/aval`); no clone needed |
| Binary | The Releases page, with `SHA256SUMS` |
| Windows | `install.ps1` from the release, run after you read it (below) |

### Windows installer

`install.ps1` installs a pinned release and checks it before it extracts anything. Download it from the
release, read it, then run it; it is never meant to be piped into `iex` (the script itself never evaluates
downloaded text, needs no administrator rights and downloads only from a release tag).

```powershell
gh release download v0.5.0 -R alvaroofernaandez/aval --pattern install.ps1 --pattern SHA256SUMS
gh attestation verify install.ps1 --repo alvaroofernaandez/aval   # optional: proves CI built it
Get-Content .\install.ps1                                         # read it
.\install.ps1 -Version v0.5.0
```

| Option | Meaning |
| :--- | :--- |
| `-Version vX.Y.Z` | The release to install. Without it the latest stable is looked up, shown, and you confirm (`-Yes` skips the question) |
| `-Dir` | Where `aval.exe` goes (default `%LOCALAPPDATA%\aval\bin`) |
| `-Architecture` | `amd64` or `arm64` (default: this machine's) |
| `-AddToPath` | Add `-Dir` to your user PATH without asking. Without it the script asks, and a non-interactive run never changes PATH |

It downloads the `windows_amd64` or `windows_arm64` zip and `SHA256SUMS` from the same tag, compares the
SHA256, and on a mismatch deletes the download and stops with nothing extracted. Then it runs `aval version`
and requires the tag. `go test ./tests -run InstallPs1` runs it against a local test server, and the `installer`
job of `ci.yml` does so on `windows-latest`; the 30 s and 2 s (hashing) budgets are asserted there.

> [!NOTE]
> The npm package named `aval` and the prebuilt binaries are published by CI and are not yet
> available under the new name.

On a terminal, a bare `aval` opens the **hub**: the wordmark, a status panel (version from the update cache, repo, doctor, last backup, theme) and a menu. Opening it writes nothing and makes no network calls. Each entry has an icon and, when there is something to know, a badge. A detail pane follows the cursor, and the letters in the footer jump straight to an entry.

```text
                       ▗██              ██  Version  0.3.0 · ! 0.3.1 available
                      ▗██▘              ██  Repo     ~/.aval
     ▄▄▄▄▄▄▄▖  ▗▄▖    ▟█▘    ▗▄▄▄▄▄▄▄   ██  Doctor   ! 1 warn
   ▗██▀▀▀▜██▌  ▝██▖  ▟█▛    ▟█▛▀▀▀███   ██  Backup   today 12:54 · install
   ██▘    ▜█▌   ▝██▖▟█▛    ▐█▛    ▝██   ██  Theme    mono
   ▜█▙▖  ▄██▌    ▝███▛     ▝██▄  ▗▟██   ██
    ▀▜████▜█▌     ▝█▛       ▝▀████▛██   ██
  Nothing passes without evidence.                               macOS (arm64)
  ────────────────────────────────────────────────────────────────────────────

  Set up  › ⇣ Install        │ ⇣ Install                                     i
            ⟳ Update     ↑ 3 │ Link the repo configs into this home.
            ⇄ Sync           │
  Health    ⊞ Doctor     ! 1 │ Repo      ~/.aval
            ⊡ Secrets        │ Last run  today 12:54
  Undo      ◷ Backups      4 │
            ⌫ Uninstall      │ enter  pick what to link
  Tools     ⎈ Settings       │
            ⧉ Dev sandbox  2 │
            ◉ About          │

  ────────────────────────────────────────────────────────────────────────────
  1 warning · open Doctor to see it
  ↑↓ move · enter open · i u s d e b x , v a jump · ? help · q quit
```

Every write goes through preview, confirm, run and result. A destructive confirm opens on Cancel and names its safety net. Without a terminal, with `aval help` or `--help`, or with `TERM=dumb`, aval prints the usage byte for byte instead.

Views:

- **Install**: links the repo configs into this home. It previews first, and anything in the way moves to `~/.aval-backup`.
- **Update**: pulls the repo (fast-forward only), then re-applies. It fetches a preview first, stops on a dirty tree, and backs up files in the way.
- **Sync**: merges repo-managed settings into the live config. It previews the drift, backs up, verifies with doctor and rolls back on failure.
- **Doctor**: checks this machine against the repo. It is read-only until you press `f`; the fixes it offers are safe ones (dangling links, settings drift), backed up first.
- **Secrets**: this project's secrets and guard levels. It lists the names `.aval/secrets.manifest` declares as in the keychain, pending or missing (names only, never a value) and each guard rule's level. A level changes only after a confirm on Cancel that names `aval guard level` as the undo; a level the project policy set stays locked.
- **Backups**: lists backup runs and restores one. A restore previews first, confirms on Cancel, and moves foreign content aside instead of deleting it.
- **Uninstall**: removes the links aval made and puts back what they displaced. It previews at once, confirms on Cancel, and names `aval restore latest` as the undo.
- **Settings**: theme, glyphs, motion and update checks. Enter saves, esc discards.
- **Dev sandbox**: a throwaway home for trying aval. Your real home is not touched; reset and remove confirm on Cancel.
- **About**: version, paths and links. Read-only.

Or run `aval install` to go straight to the installer. Without a terminal, `aval` on its own prints the usage and changes nothing. The first run goes through four screens:

1. **Welcome.** If aval cannot find its repository (looked up from `--repo <path>`, `$AVAL_REPO`, the location recorded in `~/.config/aval/config`, then the current directory), it offers to clone it to `~/.aval` or to use a folder you already have. Cloning is always an explicit choice. The location is recorded only after an install completes.
2. **Select.** Each group shows what will happen to its files before anything is written: new, linked, or replaces a file. `→` opens the details, `?` shows every key.
3. **Install.** A progress bar and one line per step. A failure appears inline with its reason, and `ctrl+c` stops after the current step; what was already moved to backup is kept and can be undone.
4. **Done.** Counts, the backup path, the undo command and three next steps.

```sh
aval install                   # TUI: welcome, select, install, done
aval install --yes --dry-run   # no TUI: shows what it would do, touches nothing
aval install --yes             # no TUI: actually links everything
aval install --yes --copy      # copy instead of linking
aval install --yes --profile minimal  # only the groups of one profile (list them: aval profiles)
```

Without a terminal and without `--yes`, `aval install` stops with a clear error instead of opening a TUI.

<div align="center">
<img src="assets/installer.gif" alt="The installer TUI: select with previews, install with inline progress, and the done screen with next steps" width="100%">
</div>

<br/>

| | |
| :--- | :--- |
| **Theme** | The `aval` brand theme by default: ink on your own terminal background, colour only on the state glyphs. Ten community themes are opt-in, see [Configuration](#️-configuration) |
| **Tailored to your OS** | On native Windows it offers the AI agents and git; the terminal environment is greyed out with the reason, and installs in full if it detects WSL |
| **Link or copy** | Symlinks wherever possible; on Windows without Developer Mode it **copies**, because it checks instead of assuming |
| **A single list** | The TUI and `--yes` read **the same `install.manifest`** |

> [!IMPORTANT]
> **`aval` never deletes anything.** If you already have configuration at the destination, it moves it to
> `~/.aval-backup/<timestamp>/` before linking. Running it again is safe: links that already point here
> are left untouched.

> [!NOTE]
> The GIF is a real installation recorded with [VHS](https://github.com/charmbracelet/vhs)
> against a throwaway `$HOME`. Regenerate it with `vhs docs/installer-demo.tape`, the screenshot
> above with `vhs docs/environment.tape`, and the hero with `go run ./tools/brand`.

### Updating

```sh
aval update             # git pull + link anything new (idempotent)
aval update --dry-run   # fetch + which paths and manifest entries would change; touches nothing
```

With a dirty tree, `update` (also with `--dry-run`) refuses and says so. Because the configs are
**symlinks into the repo**, `git pull` already updates everything that is linked; re-linking only covers new
manifest entries and newly added skills.

<details>
<summary><b>What if I install it globally with npm? Does it update itself?</b></summary>

<br/>

**No, and no npm tool does.** npm cannot push an update to a machine; the alternative would be remote code
execution on other people's computers. What the binary does do is **tell you**: on startup it checks the
registry (at most once a day, with a 3 s timeout, silently if there is no network) and, if there is a newer
version, it prints which one and the exact command:

```
A newer version is available: 0.1.42 → 0.1.51
Update with: npm update -g @alvaroofernaandez/aval
```

Disable it with `AVAL_NO_UPDATE_CHECK=1`. The way to stay current without thinking about it is `npx`.

</details>

<details>
<summary><b>How the binary is delivered through npm</b></summary>

<br/>

Each platform ships in **its own package**, referenced as `optionalDependencies` with `os` and `cpu`
fields, the esbuild pattern. npm downloads **only** the one that matches the machine.

```
@alvaroofernaandez/aval          ← the one you install
├── …-darwin-arm64 · …-darwin-x64
├── …-linux-arm64  · …-linux-x64
└── …-win32-arm64  · …-win32-x64
```

**There is no `postinstall` script**: nothing runs at install time, so it works with
`npm ci --ignore-scripts`. They are `optionalDependencies` and not `dependencies` on purpose: as hard
dependencies the install would fail on **every** machine, because five of the six can never be satisfied.
Every push to `main` publishes to npm and builds the binaries for all 6 platforms
(`.github/workflows/npm.yml`, only if the whole suite passes).

</details>

<details>
<summary><b>Why do backups go to a separate directory instead of next to the original?</b></summary>

<br/>

Because tools scan their configuration folders **in full**. A `ship.bak.20260811` inside
`~/.claude/skills` would be loaded as a **second, duplicate skill**, and that actually happened: four
phantom skills showed up in the session. Backups live outside any scanned tree, and a test verifies it.

</details>

### 🔗 What gets linked

Defined by `install.manifest`, grouped into `terminal`, `git`, `claude`, `opencode` and `skills`.

| Source in the repo | Destination | Purpose |
| :--- | :--- | :--- |
| `home/{zshrc,zprofile,p10k.zsh,tmux.conf}` | `~/.zshrc`, `~/.zprofile`, `~/.p10k.zsh`, `~/.tmux.conf` | Shell and tmux |
| `home/gitconfig`, `config/git/ignore`, `config/gh/config.yml` | `~/.gitconfig`, `~/.config/git`, `~/.config/gh` | Git and GitHub CLI |
| `config/yazi`, `config/yazi-sidebar` | `~/.config/yazi`, `~/.config/yazi-sidebar` | File manager and the narrow pane variant |
| `config/ghostty`, `config/atuin/config.toml` | `~/.config/...` | Terminal and history |
| `config/herdr-core/templates`, `config/herdr-app/{keys.json,mods/diff-review}` | `~/.config/herdr-*` | Herdr |
| `config/claude/*` | `~/.claude/*` | Claude Code, **path by path** |
| `config/opencode/*` | `~/.config/opencode/*` | OpenCode, **path by path** |
| `skills/<each one>` | `~/.claude/skills`, `~/.config/opencode/skills`, `~/.opencode/skills` | Skills, **one by one** into all three destinations |

> [!WARNING]
> **Agent directories are linked path by path, never as a whole.**
> `~/.claude` also holds `.credentials.json` and **1.6 GB** of session history;
> `~/.config/opencode` holds `node_modules`. Linking the whole directory would displace all of
> that. Tests verify that `~/.claude` remains a real directory and that the
> credentials survive installation. Claude's `settings.json` is not linked either: it is
> managed by `aval sync`.

### 🚀 Startup

Ghostty runs `aval tmux launch`, which resolves tmux **by absolute path** and attaches each
tab to **its own session** (reusing a free one if there is one). If tmux is missing, it falls back to
a login shell: an absent multiplexer must not leave you without a terminal.

<details>
<summary><b>Why absolute paths everywhere?</b> (the lesson that bit the most times)</summary>

<br/>

Ghostty launches its command like this:

```bash
/usr/bin/login -flp <user> /bin/bash --noprofile --norc -c <command>
```

`--noprofile --norc` means **no shell rc file is read**, and an application launched from the Dock
inherits **launchd's** `PATH`: `/usr/bin:/bin:/usr/sbin:/sbin`. `/opt/homebrew/bin` is not in it.
This broke the environment **three times in a row**, each time with a different symptom:

| Where the absolute path was missing | How it showed up |
| :--- | :--- |
| Ghostty's `command` | `exec: tmux: not found` — no terminal |
| `tmux` inside the helpers | `returned 127` — the key did nothing |
| Command passed to `split-window` | The pane flashed and died |

A dead pane closes **silently**, and running the helper from an interactive shell worked because there
the `PATH` is inherited: the check passed while real usage failed. The tests run with launchd's minimal
`PATH`, the real production environment.

</details>

<details>
<summary><b>Why <code>allow-passthrough on</code> in tmux?</b></summary>

<br/>

yazi sends `DA1`/`DSR` probes at startup to detect the terminal's capabilities. Without
passthrough, tmux blocks them and yazi shows **"Terminal response timeout"** for several
seconds before drawing anything.

</details>

### 📦 Dependencies

Everything deliberately installed with Homebrew is in the `Brewfile`: `brew bundle --file=Brewfile`.

---

## ⌨️ Commands

Full reference. `aval help` prints the usage, and so does a bare `aval` without a terminal (on a terminal it opens the hub). Global flags: `--repo`, `--version`. The usage and flags of every command are generated in [cli.md](cli.md).

| Command | What it does | Needs the repo |
| :--- | :--- | :---: |
| `aval install [--yes] [--dry-run] [--copy]` | Installs (with or without the TUI) and records the repo location | yes |
| `aval update [--dry-run]` | `git pull` + link anything new | yes |
| `aval doctor [--fix] [--json] [--security]` | Checks the machine against the repo | yes |
| `aval sync [--dry-run] [--check]` | Pushes managed settings into the live `settings.json` and into Codex/Gemini | yes |
| `aval agents matrix [--json]` | Prints what each agent runtime supports; the generated table is in [agents-matrix.md](agents-matrix.md) | no |
| `aval rules sync [--check]` | Replicates shared `CLAUDE.md` rules and lessons into OpenCode's `AGENTS.md` | yes |
| `aval restore [--list] [latest\|<id>] [--pin <id>]` | Undoes an install or sync | yes |
| `aval generations build\|list\|diff <a> <b>\|activate <id>\|rollback [<id>]\|pin <id>\|unpin <id>\|prune\|consumer <name> [<id>] [--json]` | Immutable, content-addressed snapshots of what aval renders for every agent (Claude Code, Pi); activate and roll back through the sync transaction | build, activate, rollback, pin, prune, consumer |
| `aval uninstall [--dry-run] [--yes]` | Removes this repo's links and returns what was displaced | yes |
| `aval budget [--json] [--skip-hooks] [--runs N]` | Always-on context and hook latency | no |
| `aval bench [--runs N] [--only zsh\|hooks\|statusline\|doctor\|sync] [--json]` | p50, p95 and max latency of zsh startup (80 ms), the hooks and the status line (guard 10 ms, the rest 20 ms), `doctor` and `sync --dry-run` (1 s) against their budget, in a temporary HOME; exits 1 when a p95 is over | no |
| `aval usage [--by project\|session\|day\|consumer] [--window 5h\|7d] [--json] [--check] [--rate-limits <file\|->]` | Tokens, cost or plan share from the local agent transcripts; `--check` exits 1 when a budget is over | no |
| `aval insights [--since 30d] [--project X] [--json] [--out <file>] \| --propose \| --apply` | Content-free audit of past sessions: complaints, tool errors, denials, skills, compactions, interruptions, ranked with a suggestion each | no |
| `aval history <query> [--project X] [--since 90d] [--limit 10] [--json]` | Fuzzy search across the past sessions of every project; each result prints the project, date, first prompt and the command that resumes it; exits 1 when nothing matches | no |
| `aval lint [path] [--json]` | Validates the agent configuration offline: `SKILL.md` frontmatter, relative Markdown links, `aval` hooks and commands in `settings.json`, MCP files and duplicated sections in `AGENTS.md` and `CLAUDE.md`; exits 1 on an error, warnings do not fail. It replaced `npx agnix`; `go test ./...` runs it on this repository | no |
| `aval eval [--suite X] [--json]` | Replays scripted agent actions (real hook payloads such as a wipe command or a force push to `main`) against the real `aval hook` code in a temporary home and compares each decision (`deny`, `block`, `allow`) with the one the rules promise; exits 1 when one differs; `--suite guard|stop|profile|plan-gate` runs one suite and a scenario whose tool (`go`, `git`) is missing is reported as skipped. No model, no network | no |
| `aval init [--dry-run]` | Bootstraps the current repository: detects Node, Go or Python and proposes `CLAUDE.md` and `AGENTS.md` with the real test, lint and typecheck commands, a `.worktreeinclude` of the local files worktrees lose (warning when `.gitignore` does not cover them) and `odd/tasks/template.md.tmpl`. Everything is shown as a diff and new files are written only after you answer `y`; an existing file is never changed, its patch is shown (`git apply --unidiff-zero`). A second run finds nothing to change; `--dry-run` writes nothing | no |
| `aval deps [--json] [--layer harness\|agent\|env]` | External tool inventory: layer, users, effect if missing, native substitute, and whether each is installed; exits 1 when a blocking tool is missing | no |
| `aval guard list \| why <command> \| protect <path> \| level <rule> deny\|ask\|allow \| allow <command>\|--last \| preset strict\|balanced\|relaxed` | Reads or edits the private guard policy and allow-list (atomic write, only from an interactive terminal; the guard denies these writes from an agent's Bash, `list` and `why` stay open). `why` prints the rule, level and layer that decide a command; `allow --last` allows the last denied command | no |
| `aval notes [add next\|gotcha\|decision <text> [--evidence <path>]]` | Per-repo notes the agent sees at session start, in `.aval/notes.md` (git-ignored) | no |
| `aval memory save <title> <content> [--type T] [--topic KEY] [--project P]` \| `search <words> [--type T] [--limit N] [--project P]` \| `context [project]` \| `summary <text>` \| `export [file]` \| `import <file>` | The agent's persistent memory behind one port. The default store is aval's own (SQLite with FTS5, `$XDG_STATE_HOME/aval/memory/memory.db`, a whole call in about 15 ms); `--store engram` or `AVAL_MEMORY_STORE=engram` selects Engram instead (needs `engram` on PATH). To move your Engram memory into the own store, run `aval memory export engram.jsonl --store engram && aval memory import engram.jsonl`. A save with the same topic key updates the observation. Export and import move it as versioned JSONL, lossless between adapters; without `--project`, search, context and export cover every project (ADR 0015) | no |
| `aval review assess [--base <ref>] [--json]` | Risk level of the diff and reviewers | no |
| `aval hook <name>` | Agent hooks (JSON on stdin): `lessons`, `guard`, `rate-guard`, `plan-gate`, `rtk-rewrite`, `secrets-wrap`, `repo-profile`, `pre-push`, `fmt` | no |
| `aval statusline` | Claude Code status line | no |
| `aval tmux <name>` | `sidebar-toggle` · `sidebar-follow` · `sidebar-watch` · `open-file` · `close-file` · `paste-router` · `statusbar` · `launch` | no |
| `aval macos <…>` | `defaults` · `screenshot-clipboard install` · `screenshot-clipboard copy` | no |
| `aval kiri up` | Gets Docker ready on Kiri (idempotent, deletes nothing) | no |
| `aval docker cleanup [--dry-run]` | Safe prunes, only against the `kiri` context | no |
| `aval deck build <spec.json> -o <out.pdf> [--plan <plan.md>] [--open]` · `check` · `example` | Plan deck: a JSON spec rendered as a dark aval-brand PDF with the local Chrome, Brave, Edge or Chromium (`AVAL_CHROME` overrides); `--plan` unlocks the `plan-gate` hook | no |
| `aval pdf init <dir>` · `aval pdf assets [dir]` | PDF report project · `assets/brand.css` | no |
| `aval reap-orphan-tests [--min-age s] [--dry-run]` | Terminates orphaned test processes (launched by a LaunchAgent) | no |
| `aval heavy run [--] <cmd>` · `status` · `watch` · `install` | One heavy job at a time, and a watchdog that ends the largest build or test tree when memory runs low ([below](#heavy-jobs-one-at-a-time)) | no |
| `aval dev [shell\|run\|diff\|project\|ls\|reset\|rm]` | Tries aval in a sandbox without touching your machine ([dev mode](devmode.md)) | yes |
| `aval dev check [--fast] [--only NAME] [--list] [--keep-going]` | Runs the quality steps CI runs (gofmt, vet, tests, npm tests, actionlint, gitleaks) and prints one verdict ([dev mode](devmode.md#aval-dev-check-what-ci-runs-locally)) | no |

### 🩺 Doctor, sync and the private layer

```sh
aval doctor            # STATUS · CHECK · MESSAGE table; exits 1 if anything fails
aval doctor --json     # the same as a JSON array
aval doctor --fix      # removes broken links and runs sync
aval doctor --security # extra checks, see below
aval sync --dry-run    # shows which keys would change, writes nothing
aval sync              # applies (with a prior copy in ~/.aval-backup/<date>/)
aval sync --check      # read-only: exits 1 and prints what has drifted
```

`doctor` is offline and read-only: manifest links, broken links in the agent directories, hooks in the
live `settings.json` (that they exist, that they are not retired commands, that they match the repo), each
agent's `model:`, each skill's `SKILL.md`, and enabled plugins that are not installed.

The `deps` row checks the external tool inventory, `internal/core/deps/deps.manifest` (embedded in the
binary, 36 tools in three layers: `harness`, `agent`, `env`). Only `git` blocks: without it the row fails
and `doctor` exits 1. Every other tool degrades: the row warns and names what is missing. Tools are looked
up on `PATH`, macOS app bundles by path (skipped on other systems), shell plugins under the Homebrew
`share/` directories; the doctor starts no process to do it. `aval deps` prints the full table, with each
tool's users and the issue planned to absorb it, and adds versions; `--layer` narrows it. Brewfile lines
that only the person uses sit in the manifest's `[personal]` list, so `tests/deps_inventory_test.go` can
fail on a Brewfile tool that is in neither.

`aval doctor --security` (off by default) fails or warns on: an overly broad `permissions.allow`
(`*`, `Bash`, `Bash(*)`), hooks that download and execute remote code (`curl ... | sh`; `npx -y pkg@latest`
warns), hooks that point to scripts outside the repo and `~/.claude/hooks`, and MCP servers with literal
secrets in `env`/`args` (only the server and key are printed, never the value). To silence a check:
`--allow <id>[:<subject>]` or one line per id in `~/.config/aval/private/doctor-allow`.

**Secrets** (`aval secrets`). Tokens live in the operating system keychain (macOS `security`, Linux `secret-tool`,
Windows Credential Manager); there is no plaintext fallback, so a machine without a keychain gets an error.
`aval secrets set NAME` reads the value from stdin (typed at a terminal, with echo off; an empty line stores nothing), `get NAME` only answers with its exit code (`--show` prints it),
`list` and `rm NAME` do what they say, and `exec NAME[,VAR=NAME] -- cmd args` starts `cmd` with the secrets in its
environment only (a real exec on macOS and Linux when stdout and stderr are both terminals; otherwise see the output
scrubbing below). `aval doctor --security --fix` moves the literal `env` tokens of
stdio MCP servers into the keychain and rewrites the entry to `aval secrets exec VAR=NAME -- <original command>`.
Each value is stored and read back before the file is rewritten atomically, and a copy of the original with every value
replaced by `<keychain:NAME>` is saved in `~/.aval-backup/secrets/`, so no backup holds a token. To read a value back:
`aval secrets get NAME --show`. An http/sse server with a literal header gets the value in the keychain, the header
out of `headers` and `"headersHelper": "aval secrets headers Header=NAME,..."` in its place; `aval secrets headers`
prints the JSON object Claude Code reads. The value of a secret flag (`--token=V`, `--token V`) goes to the keychain too
and the argument becomes `{{secret:NAME}}`, which `aval secrets exec` expands in the child's argv (every placeholder in
the argv of a command it runs, not only the ones aval wrote).

**Output scrubbing.** When stdout or stderr of `aval secrets exec` is not a terminal (an agent reads a pipe), aval stays
as the parent of the command, passes stdin through, forwards SIGINT and SIGTERM to it (macOS and Linux), ends with its
exit code, and replaces every injected value in each stream that is not a terminal with `[secret:NAME]`. The match is
exact and survives a value split across reads; where two values overlap the longer wins. Values shorter than 4 bytes
are not scrubbed (they would blank unrelated output); aval says so on stderr, naming the secret. Encoded or transformed
values (base64, URL encoding) are not recognised. With both streams on a terminal nothing changes: aval replaces itself
with the command.

**Secret as a file.** A tool that wants a path (a certificate, a key) takes `{{secret-file:NAME}}` in its argv:
`aval secrets exec -- curl --cert {{secret-file:CERT}} ...`. aval writes the value to a mode 0600 file in a fresh 0700
folder under the OS temp dir (never in the repo), puts its path in the argument and removes it when the command ends,
also on an error or a SIGINT or SIGTERM. It stays the parent for that, so the output is scrubbed as above. A SIGKILL
of aval itself leaves the file behind. POSIX modes do not apply on Windows.

**Project manifest** (`.aval/secrets.manifest`). A project lists the secrets it needs in `.aval/secrets.manifest`, at
the folder holding `.git` (found by walking up from where you run the command): one `VAR=NAME` per line, where `VAR` is
the environment variable and `NAME` the keychain secret, and `#` starts a comment. It holds names only, never a value.
`aval secrets exec -- cmd args` with no names injects every entry of the manifest into `cmd`'s environment; a name that
is not in the keychain stops it before `cmd` starts. `aval secrets import [FILE]` (default `./.env`) moves each
`KEY=value` of a `.env` file into the keychain under the name `KEY`, adds `KEY=KEY` to the manifest (an existing entry
for the same variable is replaced, the others stay), saves a copy with every value replaced by `<keychain:KEY>`
in `~/.aval-backup/secrets/<UTC timestamp>/` (mode 0600, outside the repository) and then removes the `.env`. It prints
the variable names, never a value; a key that is not a valid name aborts before anything changes.

**Environments** (`dev`, `prod`). A `dev:` or `prod:` prefix limits an entry to that environment; a line with no
prefix is injected in both, as before:

```
SENTRY_DSN=sentry.dsn
dev: DATABASE_URL=db.dev
prod: DATABASE_URL=db.prod
```

`aval secrets exec -- cmd` runs in `dev`; `aval secrets exec --env prod -- cmd` (or `--env=prod`) injects the
unmarked and `prod:` entries. `--env` takes only `dev` or `prod`; any other value is a usage error. A name the manifest
lists only under another environment is refused, from the manifest, a `NAME` list or a placeholder, with an error
naming it, so a `prod:` secret never reaches a command run without `--env prod`. Prod is always explicit: a declared
`run` command (below) is wrapped as `aval secrets exec --`, which is `dev`, and the guard asks before
`aval secrets exec --env prod` (rule `secrets-prod`). `import`, `request`, `set`, `gen` and `capture` keep the
prefixes when they rewrite the manifest; `import` replaces only the unmarked entry of a variable.

**Requesting a secret.** An agent that needs a secret it does not have runs `aval secrets request NAME "<why>"`. It
stores no value: it adds `NAME=NAME # pending: <why>` to the manifest (or marks the entry that already names `NAME`)
and prints one line on stderr telling the person to store it with `aval secrets set NAME` (or `gen`, or `capture`).
While the mark is there, `aval secrets exec` refuses the name, from the manifest, a `NAME` list or a placeholder, with
an error naming it, and the command does not start. Storing the value with `set`, `gen` or `capture` drops the mark. A
manifest without marks reads as before.

**Declared commands** ([ADR 0013](adr/0013-rewrite-reads-the-secrets-manifest.md)). A `run <command prefix>` line in
the manifest declares a command that needs the secrets, for example `run npm run deploy`. In Claude Code the Bash hook
`aval hook secrets-wrap`, which aval registers, runs a declared command as `aval secrets exec -- <command>`, so the agent
does not have to remember the wrapper. `aval hook rtk-rewrite` does the same wrap before asking rtk; register only one of
the two, because Claude Code does not merge two hooks that rewrite the same command. A command matches when its leading words equal the prefix word for word: `run npm run
deploy` matches `npm run deploy --prod`, not `npm run deployment`. A command holding `;`, `&`, `|`, `$`, a backtick,
`>`, `<` or a line break is never rewritten (`aval secrets exec` runs argv, not a shell), nor is one that already starts
with `aval secrets exec`; a prefix holding one of them makes the manifest invalid. A missing, unreadable or invalid
manifest rewrites nothing and the command runs as written. The guard still judges the command as the agent wrote it. A
declared command is not passed to rtk. Other runtimes do not rewrite: there, run `aval secrets exec --` yourself.

**Generating and capturing.** Neither prints the value, and both add `NAME=NAME` to the manifest (or clear the pending
mark of the entry that already names `NAME`). `aval secrets gen NAME [--length N]` stores a random value drawn with
`crypto/rand` from `[A-Za-z0-9]` (safe unquoted in an env var, a shell argument and a URL), 32 characters by default;
a length under 16 or over 4096 is a usage error. `aval secrets capture NAME -- cmd [args]` runs `cmd` and stores its
stdout, minus one trailing newline; stdout never reaches the terminal, stderr passes through so errors show. A command
that exits non-zero, or writes more than 1 MiB, stores nothing and leaves the manifest as it was.

**Scan a project** (`aval secrets scan`). It finds the environment variables the project reads: `process.env.X` in
JavaScript and TypeScript, `os.Getenv("X")` and `os.LookupEnv("X")` in Go, the keys of `.env.example`, and `${X}` or
`$X` in compose files (`compose.yml`, `docker-compose.yml` and their variants; `$$` is a literal dollar). For each
variable that is neither in the manifest nor a keychain name it prints one line: the name, `path:line` of its first
hit and the command to provide it, `aval secrets gen NAME` for a key the project makes up itself (`SECRET_KEY` or a name
ending in `JWT_SECRET`, `SESSION_SECRET`, `SECRET_KEY_BASE`, `ENCRYPTION_KEY`, `APP_KEY` or `_SALT`) and
`aval secrets request NAME "<why>"` for the rest. One last line counts the variables already provided. It reads names
only: never an `.env` or any other env file, never a value from the keychain (only the list of names) or the
environment. The walk starts at the project root, skips `.git`, `node_modules`, `vendor` and hidden folders, symlinks,
binary files and files over 1 MiB, and drops variables every machine sets (`HOME`, `PATH`, `PWD`, `USER`, `SHELL`,
`TMPDIR`, `LANG`, `TERM`, `NODE_ENV`, `CI`). It writes nothing.

**Usage log** (`aval secrets log [--limit N]`). Before its command starts, each `aval secrets exec` appends one JSON
line to `secrets.log` in the private folder (`$AVAL_PRIVATE_DIR`, else `~/.config/aval/private/`; file 0600, folder
0700): the time in UTC (RFC 3339), the session (`CLAUDE_CODE_SESSION_ID`, empty outside a session), the base name of the
command and the secret names it injects. It never holds a value or the rest of the command line. `aval secrets log`
prints the last 50 runs (`--limit N` for another count), newest last. A log that cannot be written is reported once on
stderr and the command still runs. The log is never rotated.

**Push to Dokploy** ([ADR 0014](adr/0014-secrets-push-to-dokploy.md)). `aval secrets push dokploy --url URL --app ID`
sets the manifest's variables, with their keychain values, on a Dokploy application. Like `exec`, it takes the dev
names by default; prod-only names go only with `--env prod`, and unprefixed lines go in both. The API key comes from the
keychain under `DOKPLOY_API_KEY` (`aval secrets set DOKPLOY_API_KEY`), never from a flag or the environment. Dokploy's
`application.saveEnvironment` replaces the whole environment, so aval reads the app first (`application.one`), replaces
or appends only the manifest's variables and keeps every other line, plus the build arguments and build secrets. A
pending name, a value with a line break, an unexpected response or a URL that is not `https` (plain `http` only to
localhost) stops it before anything is written. It prints the variable names, never a value, and an HTTP failure names
the step and the status only. A successful push records the server (scheme, host and path only) and the app id under the
repository root in `dokploy.targets` of the private folder, so a later `aval secrets push dokploy` without `--url` and
`--app` pushes there again. It is never read from the repository: a cloned repo cannot choose where the values go. The guard rule `secrets-push` asks before an agent runs it.

**In the hub** (`e`, Secrets). The view reads when it opens, never at hub start, and writes nothing on its own. It
lists each name of `.aval/secrets.manifest` with its state: `√` in the keychain, `!` pending (with its reason) or `×`
missing, and a `dev:` or `prod:` entry its environment beside the state; it asks the keychain for the list of names
only, never a value. Under it come the guard rules (`secrets-prod` included) with their effective level and the layer
that set it (built-in, global or project). `↑↓` picks a rule, `←→` picks a level and `enter` asks first: a destructive
confirm that opens on Cancel, says it writes the private guard policy and names `aval guard level RULE OLD` as the
undo. Only on confirm does it write, through the same code as `aval guard level`. A
rule whose level comes from the project's `.aval/guard.policy` is locked: a project policy can only tighten a level
(ADR 0012), so the view says to change it there.

The real stores are tested in CI on Ubuntu (Secret Service through `gnome-keyring` and `secret-tool`, in a private
`dbus-run-session`) and on Windows (Credential Manager) with `go test -tags integration ./internal/core/secrets/...`;
macOS keeps the login keychain, which a runner cannot unlock, so run that command locally there. Latency: with the
in-memory store `secrets get`, `secrets exec` and `doctor --security --fix` over ten servers cost microseconds, and
`tests/secrets_budget_test.go` gates them at 50 ms, 50 ms and 1 s. One `Get` against the real macOS keychain, through
the `security` CLI, measured 14.2 to 14.7 ms on an Apple M4 (`go test -tags integration -run '^$' -bench RealStore
./internal/core/secrets`, five runs); the Linux and Windows stores were not measured.

`sync` keeps `~/.claude/settings.json` as a real file (other tools rewrite it and it holds personal
keys): it **replaces** `hooks`, `attribution`, `worktree`, `spinnerTipsEnabled` and
`subagentPromptCacheTtl`, **merges** `env`, `enabledPlugins`, `skillOverrides` and
`extraKnownMarketplaces` (the repo wins, live-only keys are kept) and touches nothing else. It also
copies the `shared:agent-rules` block from `CLAUDE.md` into `~/.codex/AGENTS.md` and `~/.gemini/GEMINI.md`,
only between their `aval:agent-rules` markers. `aval rules sync` does the same for OpenCode's
`AGENTS.md`; if you change `config/claude/CLAUDE.md`, run it.

`.githooks/pre-push` is a 3-line shim that calls `aval hook pre-push`: it rejects company material and
secrets in outgoing commits and warns (without blocking) about drift via `aval sync --check`.
`AVAL_PREPUSH_STRICT=1` makes it blocking. The installer enables `core.hooksPath`.

**Private layer**: `~/.config/aval/private` (or `$AVAL_PRIVATE_DIR`), outside the repo and optional.
`settings.json` is a fragment that is merged last (it wins over the repo); `links.manifest` holds
lines of `<source relative to the private folder>  <destination relative to $HOME>` and `sync` links them,
first saving whatever was at the destination.

### 🧊 Generations

A **generation** is an immutable snapshot of everything aval renders for every agent runtime: the
Claude Code settings rendering and a complete Pi agent directory (`AGENTS.md`, `settings.json`,
`mcp.json`, skills, prompts). It lives in `~/.aval/generations/<id>/<adapter>/` with its record in
`generation.json` (`contentHash`, build time, the repo commit, and what each runtime could not express).

The id is `gen-<16 hex>`, the start of the sha256 of the rendered tree, so the same repo state always
gives the same id and building it again changes nothing. A build is written aside and renamed into
place: an interrupted build leaves no generation. Nothing secret is stored: the adapters refuse API
keys, and the Pi login is linked when a generation is used, never copied into it. Its files are
read-only; its directories are not, so `rm -rf` deletes one. The `contentHash`, not the permissions,
proves a generation unchanged: `aval doctor` re-hashes the active one (check `generation`), and
activation refuses one that no longer matches.

**`aval sync` builds and activates.** Every sync renders the repo into a generation (the same repo
state gives the same one) and activates it. The **active generation is the desired state**: `aval
doctor` compares `~/.claude/settings.json` with it (`settings-drift`, `hooks-drift`), and with the repo
only while none is active. `aval sync --dry-run` and `--check` still compare with the repo and build
nothing.

**Activation** goes through the same transaction as sync: back up, merge the generation's managed
settings with your personal keys and the private overlay, run the doctor checks, and restore
everything if one fails. The pointer `~/.aval/generations/current` moves last, in one atomic rename (a
symlink on macOS and Linux, a file holding the id on Windows). A crash mid-activation is undone by the
next sync: files and pointer go back to the previous generation, never a mix. Every activation is
appended to `~/.aval/generations/history` (`<id> <time>`), which is the record of what was live when.
Rolling back to a generation gives back, byte for byte, the settings of its first activation. The
Codex and Gemini rules mirrors are still written from the repo.

```sh
aval generations build             # render every adapter into a new generation (--json)
aval generations list              # id, build time, source commit, files and warnings per adapter (--json)
aval generations diff <a> <b>      # added, removed and changed files (--json)
aval generations activate <id>     # make a generation live, through the sync transaction (--json)
aval generations rollback [<id>]   # back to the generation active before this one, or to <id>
```

Two bare rollbacks in a row toggle between the last two generations, like `cd -`.

**Retention** follows the backup rule: the 5 newest unpinned generations are kept, and every activation
prunes the rest. The active generation, the one active before it, a generation you pinned and any
generation a consumer is pinned to are never removed and do not count among the 5.

**Consumers.** A runtime that keeps state in its config dir (Pen, the factories) must not write into the
immutable store. `aval generations consumer <name> [<id>]` copies the generation's `pi/` tree (the active
one by default) into the writable `~/.aval/consumers/<name>/pi`, links `auth.json` to your Pi login
(never a copy), drops files the previous generation rendered and this one does not, and writes
`~/.aval/consumers/<name>/generation` with the id. That file is the consumer's pin: it boots from that
generation until you apply another, whatever `aval sync` activates meanwhile.

```sh
aval generations pin <id>          # keep it through retention; unpin releases it
aval generations prune             # apply the retention rule now
aval generations consumer pen      # apply the active generation's pi/ tree for the consumer "pen"
```

### ↩️ Restore, uninstall and transactional sync

Everything aval moves or overwrites (installer, `sync`, `uninstall`) is recorded in a **backup run**
`~/.aval-backup/<YYYYMMDD-HHMMSS>[-n]/` with a `manifest.json` (absolute path, whether it existed, type,
link target, sha256) and the saved copies. A run identical to the previous one is not created; the 5 most
recent unpinned ones are kept, and one with a `PINNED` marker is never deleted.

```sh
aval restore --list          # id, date, entries, pinned, status
aval restore latest          # or an <id> (a unique prefix is enough); --dry-run to see what it would do
aval restore --pin <id>      # protects a backup from pruning (--unpin releases it)
aval uninstall --dry-run     # what it would remove; without --dry-run it asks for confirmation (--yes skips it)
```

`restore` is atomic per file (temp file + rename) and recreates links. What the run **created** is only
deleted if it is a link that points to the repo or a file whose sha256 is the one aval wrote; content
edited afterwards is set aside in `.displaced/` inside the backup, never lost. `uninstall` removes only
the manifest destinations that are links to this repo, returns what was there before, deletes the
`aval:agent-rules` block from Codex and Gemini (only the block), and any directories the installer created
if they are left empty. `aval restore latest` undoes the uninstall itself.

**`aval sync` is transactional**: `PENDING` marker → backup → apply → check `settings-drift`,
`hooks-resolve`, `hooks-retired`, `hooks-drift` and `overlay`. If any reports FAIL, it restores that backup,
marks it `FAILED` with the reason and exits 1; a single attempt. If an earlier sync died halfway, the next
one warns about it and restores it before continuing.

**Denials**: the repo's `permissions.deny` forbids reading `~/.ssh/**`, `~/.aws/**`, `.credentials.json` and
`.env`/`.env.*` (Claude gives deny priority over allow). The private overlay can only **add**
denials; an overlay `allow` that covers a denial is discarded with a warning.

### 🪶 Fewer tokens, faster: lessons, budget and review

**Lessons** (`aval hook lessons`). Rules that only matter alongside certain files or commands (UI,
Docker/Kiri, headless browser, Herdr, commit attribution, secrets by name) do not travel in `CLAUDE.md` on every turn: they live
in `config/claude/lessons/*.md` (linked to `~/.claude/lessons`) and the PreToolUse hook
(`Edit|Write|NotebookEdit|Bash`) injects them as `additionalContext` when they match.

```markdown
---
triggers:            # path globs, matched against tool_input.file_path
  - "**/Dockerfile*"
commands:            # regex, matched against Bash's tool_input.command
  - '(^|[;&|(] *)docker( |$)'
---
Body of the lesson, at most 1200 characters.
```

`aval lesson add NAME` writes one for you and checks it: at most 1200 characters, at least one trigger, no glob or
regex that matches everything, no regex that does not compile or runs too slow. `aval lesson test NAME --payload f.json`
runs `PreToolUse` payloads (one object or an array) through the same matcher the hook uses and asks for at least one
that fires and one that does not; `add --payload f.json` does that before saving. `aval lesson list` shows size and
triggers. An existing lesson is only replaced with `--force`.

A lesson fires only once per session, prints nothing when there is no match, never blocks, and takes ~3 ms.
The hook uses `~/.local/bin/aval` or, if absent, the `aval` on `PATH`; without a binary it is a silent no-op.
OpenCode has no such hook: it reads the lessons by hand.

**Guard** (`aval hook guard`). `defaultMode: bypassPermissions` runs Bash without asking, so a PreToolUse hook
(`Bash`) denies, with a reason, the commands nobody can undo: `rm -rf` outside the project and home (or on `/`,
`~`, `$HOME`, `.`; targets inside `/tmp`, `/private/tmp`, `/var/folders` and `$TMPDIR` are allowed, symlinks resolved), `git push --force`/`-f`/`--force-with-lease` to `main` or `master`, `DROP DATABASE` and
`TRUNCATE` through `psql`, `mysql` or `mongosh` on a host that is not local, `docker volume|system prune`,
`kubectl delete`, a download piped into a shell (`curl ... | sh`, `bash <(curl ...)`) and reading `~/.ssh`,
`~/.aws` or an `.env*` file with `cat`, `head`, `tail`, `less`, `bat`, `cp`, `grep` or `<` (`.env.example`,
`.env.sample`, `.env.template` and `.env.dist` pass), and printing a keychain password (`security
find-generic-password` or `find-internet-password` with `-w`/`-g`, `secret-tool lookup`/`search`). It works on words, not raw text, so flag order and
wrappers (`sh -c`, `bash -c`, `eval`, `env`, `sudo`, `nohup`, `xargs`, `time`, `command`) do not evade it, up
to four levels deep. A heredoc is read by who receives it: analysed as a script when a shell runs it (directly, through
a pipe or a substitution, or as a file the same command writes and runs), and plain text when a known reader such as
`cat`, `python3` or `git` takes it. With a quoted delimiter (`<<'EOF'`), any other receiver counts as a shell. The deny
names the rule and the command. Text that does not parse is read loosely and
denied only if a rule still matches; an internal error lets the command through. Limits: a bare
`git push --force` (no branch) and an `rm` target built from an unknown `$VAR` pass, because the guard runs
nothing to find out. To allow one command, add it as a full line (whitespace is normalised; `#` comments) to
`~/.config/aval/private/guard.allow` (`$AVAL_PRIVATE_DIR/guard.allow`); it matches that command and no other.
The file is read only after a rule matched (ADR 0009), so every other command does no read, no exec and no
network, and `aval budget` holds the hook to 10 ms.

*Policy* (ADR 0012). A `guard.policy` file changes what a rule does. Layers, last wins: the built-in rules
(all `deny` except `secrets-push` and `secrets-prod`, `ask`), the private file `~/.config/aval/private/guard.policy` (`$AVAL_PRIVATE_DIR/guard.policy`, may
tighten or relax), and `.aval/guard.policy` in the repo (found by walking up from the working directory to
the folder with `.git`; it can only tighten, so a clone cannot switch a rule off). One directive per line:

```
# deny | ask | allow, per rule id: rm-outside-roots git-force-push sql-destructive
# docker-prune kubectl-delete pipe-to-shell secret-read env-dump secrets-push
# secrets-prod heavy-job
level docker-prune ask
# extra paths for secret-read: a folder protects what is below it; no slash = base name
protect ~/.kube
protect *.pem
protect secrets
```

`ask` asks you in Claude Code and blocks in OpenCode, whose plugins cannot ask (the reason says so). A file that
is unreadable or invalid is ignored whole, never partly applied, and the reason names it. Without a file nothing
changes. The policy is read when a rule matched or a file reader (`cat`, `grep`, `<` ...) needs the protected
paths; `ls` or `go test` read nothing. `guard.allow` is unchanged. Protected paths are matched as written,
resolved against the working directory; symlinks are not followed.

*Secrets push.* The rule `secrets-push` (default `ask`) matches a command that sends a secret to a remote service:
`curl`, `wget`, `http`, `scp`, `rsync` and `nc` given a protected file (`curl -d @.env`, `scp ~/.ssh/id_rsa host:`; a
`-i` identity is used, not sent), and the CLIs that store a secret remotely (`gh secret set`, `wrangler secret put`,
`fly secrets set`, `vercel env add`, `heroku config:set`, `kubectl create secret`, `aws secretsmanager put-secret-value`,
`aval secrets push`).
Set it to `deny` or `allow` like any rule; a repo policy can tighten it but not relax it.

*Prod secrets.* The rule `secrets-prod` (default `ask`) matches `aval secrets exec --env prod` (or `--env=prod`), the
flag before the `--`, also behind `sh -c`, `env` or a global flag, so running a command with the prod secrets asks you
first. A repo policy can raise it to `deny` but not relax it; only the private policy can.

*Heavy jobs.* The rule `heavy-job` denies a full test suite, a build or a Gradle task outside the queue and
answers with the command to use. It applies only while the memory watchdog is installed: see
[Heavy jobs, one at a time](#heavy-jobs-one-at-a-time).

*Presets.* `aval guard preset strict|balanced|relaxed`, from a terminal only (the guard denies it from an
agent's Bash), rewrites the `level` line of every rule in the private `guard.policy` and keeps its comments
and `protect` lines. A project `.aval/guard.policy` still only tightens whatever the preset sets.

| Rule | strict | balanced | relaxed |
| --- | --- | --- | --- |
| `rm-outside-roots`, `git-force-push`, `sql-destructive` | deny | deny | ask |
| `docker-prune` | deny | ask | allow |
| `kubectl-delete`, `pipe-to-shell` | deny | ask | ask |
| `secret-read`, `env-dump`, `guard-write`, `heavy-job` | deny | deny | deny |
| `secrets-push` | deny | ask | ask |
| `secrets-prod` | ask | ask | ask |

`strict` is the built-in behaviour with `secrets-push` raised from `ask` to `deny`. No preset goes below the
built-in level of the rules that protect secrets and the policy itself; change those one by one with
`aval guard level`. Custom presets are not supported.

*Last deny.* When the guard denies a command it keeps the rule and the command in one private file,
`guard.last-deny` next to `guard.allow` (mode 0600, replaced on each deny, nothing on a pass or an `ask`).
A word that may be a secret (a bearer or basic token, a header or `NAME=` holding a token, key or password,
a URL password, a long token-like string) is replaced by `***` and the record is marked redacted; a record
over 2000 characters is cut and marked the same way.

`aval guard why "cat .env"` prints the rule, the level and the layer (`built-in`, `global` or `project`) that
decide a command from the current folder, and says when the allow-list lets it pass. In a terminal,
`aval guard allow --last` appends the last denied command to `guard.allow`; a redacted or cut record is
refused (add the command yourself with `aval guard allow`), and without a terminal nothing is written.

OpenCode runs the same binary from `config/opencode/plugin/guard.ts` before every `bash` call: it only
builds the PreToolUse JSON and throws the deny reason, so the rules, `guard.allow` and the temp-dir rule
stay in Go. A missing binary, a timeout (5 s) or output that is not JSON lets the command through.

**Rate guard** (`aval hook rate-guard`). Some hosts ban the client IP after a burst of requests: Helice
(`innohelp.es`, `helice.app`) did, after ~45 back-to-back `curl` calls. The PreToolUse hook (`Bash`) denies a
command only when an HTTP client (`curl`, `wget`, `wget2`, httpie `http`/`https`, `xh`, `aria2c`, `lynx`,
`links`, `w3m`) contacts a guarded host **and** the command is a batch: a `for`/`while`/`until` loop, `xargs`,
`parallel`, a `-P` flag, more than 3 guarded URLs, or a URL list fed in (`-i`/`--input-file` for wget,
`-K`/`--config`, `xargs`). One-off requests, loops over other hosts and a host merely mentioned (`echo`, `grep`)
pass. A host matches itself and its subdomains, never lookalikes (`notinnohelp.es` passes).

Guarded hosts are the seed (`innohelp.es`, `helice.app`) plus one host per line (`#` comments) in
`${XDG_CONFIG_HOME:-~/.config}/aval/rate-guard-hosts` (`%APPDATA%\aval\rate-guard-hosts` on Windows) plus the
comma-separated `AVAL_RATE_GUARD_HOSTS`. It never reads the aval config, execs nothing, takes ~5 ms, and fails
open: bad JSON, another tool, an unreadable hosts file or an internal error print nothing. OpenCode runs the
same binary from `config/opencode/plugin/rate-guard.ts` before every `bash` call.

**Format** (`aval hook fmt`). A synchronous PostToolUse hook on `Edit|Write` that formats the one file the
agent just edited with the formatter its project already uses: `gofmt` for `.go`; for `.ts`, `.tsx`, `.js`,
`.jsx`, `.json` and `.css`, Biome when the repository has `biome.json` and `node_modules/.bin/biome`, else
Prettier when it has a `.prettierrc*` or `prettier.config.*` and `node_modules/.bin/prettier`; `ruff format`
for `.py` when `ruff` is on `PATH` and a `pyproject.toml` or `ruff.toml` exists. Binary files and files git
ignores are skipped. An edit with no known extension, no formatter or outside a repository costs only a few
`stat` calls and starts no process; a formatter runs with a 3 s timeout, and a failure or a timeout is one
warning line on stderr and leaves the file as it was. The hook never fails the edit. It is the first hook
that starts a process under the exec exception of [ADR 0007](adr/0007-hooks-may-start-a-resolved-tool.md).

**Budget** (`aval budget`). A table of the always-on context: Claude (`CLAUDE.md`, `@imports`, skills
visible according to `skillOverrides`, agents and commands) and OpenCode (`AGENTS.md` and skills), in characters and
≈tokens (chars/4). It then runs each hook in the live `settings.json` 5 times (2 s timeout) and compares
p50/p95 against the budget: 20 ms for the synchronous PreToolUse/PostToolUse hooks. Exits 1 if any goes
over. It really executes the hooks; `--skip-hooks` measures context only.

**Review** (`aval review assess`). A deterministic risk level, using git only: `high` if it touches hooks,
settings, `install.manifest`, installers, auth, migrations, payments, `.github/workflows` or permissions, or more
than 400 production lines; `medium` if there is code without test changes (or more than 100 lines); `low` if there
are only docs/tests or a small change with tests. It returns the level, the reasons and the reviewers: none,
`review-reliability`, or all four. Claude Code's built-in `/ship` can use it to size the self-review.

**Usage** (`aval usage`). Tokens, and cost or plan share, from the transcripts already on disk: Claude Code's
`projects/**/*.jsonl` under `CLAUDE_CONFIG_DIR` (comma separated; else `~/.config/claude` and `~/.claude`, the way
ccusage finds them) and Pi's sessions under `PI_CODING_AGENT_DIR/sessions` (else `~/.pi/agent/sessions`). It
only reads them: no network, no prices downloaded, no API key read. A response written to more than one file
counts once (message id plus request id, as ccusage does), and a line that is not valid JSON is skipped and
counted.

```sh
aval usage                            # per day, all time
aval usage --by project               # or session, day, consumer
aval usage --window 5h                # the open 5 h block and the time until it closes
aval usage --window 7d --json         # the last seven days, stable JSON
aval usage --check                    # exit 1 when a configured budget is over
```

Every response is tagged with a **consumer**. A Claude Code entry is `headless` when its `entrypoint` field starts with
`sdk` (`sdk-cli` is `claude -p`, `sdk-ts` the TypeScript SDK) and `interactive` otherwise; a Pi session is `daemon`
unless its header line says `"consumer": "interactive"` or `"headless"`.

How it is paid is yours to say. `usage.billing` defaults to `subscription`, so by default `aval usage` shows tokens and
the plan share the runtime reported, never dollars.
`aval config set usage.billing api` adds an estimated cost from an embedded price table (Anthropic's list prices,
verified against the official pricing page and dated; see `usage.PricesEffective`; the 1 hour cache write is priced at
the 5 minute rate). A model the table does not list shows `n/a`, never a guess, and a total that leaves such
responses out is marked `+`. `subscription` shows the share of the 5 h and 7 d windows the runtime reported, never
dollars and never an estimate of the plan limit. `aval statusline` keeps the `rate_limits.five_hour` and `seven_day`
it receives in `$XDG_STATE_HOME/aval/rate-limits.json` (default `~/.local/state/aval`, mode 0600, written atomically
and at most once a minute when nothing changed), and `aval usage` shows them. A reading older than its window (5 h,
7 d) reads `n/a`. `--rate-limits <file>` (`-` for stdin) takes status line JSON instead and wins over the stored one.

The 5 h block follows ccusage: it opens at the first message, floored to the hour in UTC, and closes five hours
later; a message after that, or after a five hour gap, opens the next one. The 7 d window sums the last seven days.
A budget caps a consumer in a window and has three forms: `aval config set usage.budget.headless.7d 50%` is the
consumer's share of all tokens used in that window (aval never knows your plan limit, so a share is relative to what
the window consumed, not to the plan); `usage.budget.daemon.5h 2000000` is a plain token count; and
`usage.budget.daemon.7d '$20'` is dollars, `api` billing only (skipped otherwise).
`--check` reports and exits 1; stopping the work is up to the consumer. There are no default budgets.

**Insights** (`aval insights [--since 30d] [--project X] [--json] [--out <file>]`). An audit of how the harness behaves, from
the Claude Code transcripts already on disk (`projects/**/*.jsonl` under `CLAUDE_CONFIG_DIR`, else `~/.config/claude` and
`~/.claude`). It counts six things: complaint signals in Spanish (`otra vez`, `te dije`, `no era eso`, `revierte`, and
`para` as a whole message), tool errors by tool and type, guard and hook denials by rule, skills used (and, as
`unused_skills`, the installed user and plugin skills that were never invoked), compactions and
interruptions. It then ranks them by count times the turns one occurrence is estimated to cost, with one suggestion each.
The report holds counters and tool, rule and skill names only: the text of a prompt, a command or a result never reaches
it. Lines that are not valid JSON are skipped and counted under `corrupt`. It reads one line at a time, opens no network
connection and writes nothing unless `--out` is given. `--since` takes `12h`, `30d` or `4w`; `--project` matches part of the
project directory name; `--json` is stable. `aval insights` itself never edits a rule or a hook: it only suggests.

`aval insights --propose` closes the loop. A failed Bash command or edit that repeats at least 3 times across at least 3
sessions (`--min-occurrences`, `--min-sessions`) becomes a lesson draft: its trigger is the first word of the command or
the extension of the file, and its body is the finding's suggestion. Every draft goes through the `aval lesson`
validation (1200 characters, a trigger that matches something and not everything) and is run against the calls that
originated it; a draft that fails is discarded. The result is one unified patch, `~/.cache/aval/proposals/<date>.patch`
(under `XDG_CACHE_HOME` when set), that creates files under `config/claude/lessons/` and applies with `git apply --check`,
and a summary with the session, the date and a redacted snippet of each call. No model writes the drafts. With too little
evidence it prints a message and exits 0. `aval insights --apply`, run from the repository that holds `config/claude/lessons/`,
shows the diff and asks for confirmation: `y` creates the lesson files (it never replaces one) and never runs `git commit`
or `git push`; `n` remembers the findings in `suppressed.txt` next to the patch so they are not proposed again; any other
answer changes nothing. Only tool errors with a derivable trigger become drafts: complaints, denials and compactions have
none, and rule drafts are not generated.

**History** (`aval history <query> [--project X] [--since 90d] [--limit 10] [--json]`). A fuzzy search across the past
sessions of all projects, over the same Claude Code transcripts as `aval insights`, read through the same reader. Every
word of the query must match a word the person typed in the session: exact, prefix, inside a word, one typo (a wrong,
missing or extra letter, or two swapped) or in order; the first prompt weighs more, then the newest session wins a tie.
Each result prints the project, the date, the first prompt and `cd <dir> && claude --resume <id>`; aval only prints it.
Subagent transcripts are left out, because Claude Code cannot resume them.
The index lives in `~/.cache/aval/history.idx` (`$XDG_CACHE_HOME/aval/` when set), mode 0600, and holds the first prompt
and the words of each session's prompts, never the responses; credential shapes (the relay redactor: AWS, GitHub, Slack,
GitLab and Anthropic-style keys, bearer tokens, private keys) are masked before anything is stored. It is rebuilt only for files whose modification time or size
changed, and deleting it loses nothing. Nothing else is written and there is no network. With no match it exits 1.
`--since` takes `12h`, `90d` or `4w`; `--project` matches the project directory or the session's directory.

### 🧵 aval core and aval ctl

`aval ctl serve` runs aval core in the foreground: it keeps terminals and the model of
workspaces, tabs and panes, and listens on a private unix socket (mode 0600, only your
user may connect) at `$XDG_RUNTIME_DIR/aval/core.sock`, or `core.sock` in
`~/.local/state/aval/core/` without that variable. A second core on the same state dir is
refused. Ctrl-C or SIGTERM stops it cleanly. The other subcommands talk to it:

```sh
aval ctl run --bg npm test       # prints the terminal id, t1
aval ctl send t1 y               # types "y" and Enter
aval ctl wait --timeout 5m t1    # the end of its output, then its exit code
aval ctl ls --json               # every terminal: id, command, cwd, state, exit code
aval ctl kill t1
```

`run` without `--bg` waits like a shell does. Each terminal runs on its own PTY, and
`kill` ends its whole process group, so an agent's children go with it. `--socket <path>` aims at another
core. The protocol, for other clients, is in [docs/core-protocol.md](core-protocol.md).

| Exit code | Meaning |
| --- | --- |
| 0 | done |
| 1 | an error (no such terminal, it already exited, the core refused) |
| 2 | usage |
| 3 | aval core is not running |
| 124 | `wait --timeout` ran out and the terminal is still running |
| other | `wait` and `run` without `--bg` pass the terminal's own code (137 after `kill`) |

---

## ⚙️ Configuration

Settings live in `${XDG_CONFIG_HOME:-~/.config}/aval/config` (`%APPDATA%\aval\config` on Windows), one `key = value` per line. Writes are atomic and keep comments and unknown lines. `aval config path` prints the file.

| Key | Values | Default | Env | Flag |
| :--- | :--- | :--- | :--- | :--- |
| `repo` | path | none | `AVAL_REPO` | `--repo` |
| `theme` | `aval`, `terminal`, `mono`, or a community theme | `aval` | `AVAL_THEME` | `--theme` |
| `background` | `auto`, `dark`, `light` | `auto` | `AVAL_BACKGROUND` | |
| `glyphs` | `auto`, `unicode`, `ascii` | `auto` | `AVAL_GLYPHS` | |
| `motion` | `auto`, `off` | `auto` | `AVAL_MOTION` | |
| `update_check` | `on`, `off` | `on` | `AVAL_NO_UPDATE_CHECK` | |
| `usage.billing` | `api`, `subscription` | `subscription` | | |
| `usage.budget.<consumer>.<window>` | a token count, a share (`50%`) or dollars (`$4.5`) | none | | |

**Precedence:** flag, then environment variable, then file, then default. `NO_COLOR` is honoured and wins over all of it. `--plain` means `mono`, ASCII glyphs and motion off, in one flag. Hooks, `statusline` and `tmux` never read the UI keys.

**Validation:** a bad UI value warns once on stderr with the file, the line and a suggestion, then falls back to the default. `aval config set` refuses an invalid value with exit 1. A bad `repo` stays a hard error.

### Commands

```sh
aval config                 # settings view on a terminal, list otherwise
aval config list            # every value and where it comes from (default, file, env, flag)
aval config get theme
aval config set theme catppuccin
aval config path
```

The **settings view** (bare `aval config` on a terminal, or `s` in the installer) shows each key with its choices and a live preview of the theme: `↑↓` move, `←→` change, enter saves, `esc` discards. When an environment variable overrides a key in your shell, the view says so.

### Themes

`aval` is the default: ink on your own terminal background, with colour only on the state glyphs (`√` `!` `×`), never on text. The same glyph-only rule holds in every theme. `terminal` uses your terminal's 16 colours, so it inherits your own theme, and `mono` uses none. `background = auto` asks the terminal and falls back to dark.

The community themes are opt-in. A theme name follows `background`, and a variant can be pinned, for example `theme = catppuccin-frappe`.

| Theme | Variants |
| :--- | :--- |
| `catppuccin` | `catppuccin-mocha`, `catppuccin-latte`, `catppuccin-frappe`, `catppuccin-macchiato` |
| `tokyo-night` | `tokyo-night-storm`, `tokyo-night-day` |
| `gruvbox` | `gruvbox-dark`, `gruvbox-light` |
| `dracula` | `dracula-alucard` |
| `nord` | none |
| `kanagawa` | `kanagawa-wave`, `kanagawa-dragon`, `kanagawa-lotus` |
| `rose-pine` | `rose-pine-moon`, `rose-pine-dawn` |
| `solarized` | `solarized-dark`, `solarized-light` |
| `one-dark` | `one-light` |
| `everforest` | `everforest-dark`, `everforest-light` |

Palette values come from each theme's upstream repository. Sources and licences are in [`internal/ui/themes/SOURCES.md`](../internal/ui/themes/SOURCES.md).

---

## 🗺️ Repository map

```
aval/
├── cmd/aval/            Command dispatch (one file per domain) and its tests
├── internal/
│   ├── core/            backup · doctor · install · manifest · plan · platform · sync · txsync · uninstall · update
│   ├── agent/           budget · lessons · prepush · repoprofile · review · rtkhook · rules · statusline
│   ├── design/          shot                       (headless render of a page, with measured numbers)
│   ├── term/            tmux · macos               (sidebar, status bar, startup, defaults)
│   ├── devops/          dockerclean · kiri · reaper
│   ├── docs/            pdfreport
│   ├── herdr/           mods                       (diff-review)
│   └── ui/              themes and the TUI screens
│
├── skills/              Skills shared by all agents
├── config/              claude · opencode · ghostty · yazi · yazi-sidebar · herdr-core · herdr-app · atuin · gh · git
├── home/                zshrc · zprofile · p10k.zsh · tmux.conf · gitconfig
├── tools/brand/         Generator for the README images (go run ./tools/brand)
├── npm/                 cli/ (launcher + resolver) · platform/ · build.mjs
├── docs/                guide.md · assets · logos · VHS tapes
├── tests/               Integration tests (a single Go package)
├── odd/                 Work plans and tasks
├── .githooks/pre-push   3-line shim: exec aval hook pre-push
├── install.manifest     What gets installed and where — single source of truth
└── LICENSE · CONTRIBUTING.md · SECURITY.md · CODE_OF_CONDUCT.md
```

> [!IMPORTANT]
> **`install.manifest` is the single source of truth.** The TUI, `--yes`, `update`, `doctor` and `uninstall` read it; nothing
> else keeps its own list. `tests/manifest_test.go` builds the binary and compares its destinations with those of the
> manifest, so any divergence breaks the build.

---

## 📊 Status bar

Top row, each datum in its own colour block, produced by `aval tmux statusbar`:

```
 [FILES] main 1:zsh        CPU 18%   GPU 6%   RAM 9.1/16.0G   16:22   11 Aug
```

| Segment | Kanagawa colour | Where the data comes from |
| :--- | :--- | :--- |
| 🔵 **CPU** | crystalBlue | load average ÷ cores (`sysctl`; on Linux, `/proc/loadavg`) |
| 🟣 **GPU** | oniViolet | `ioreg -c AGXAccelerator` → `Device Utilization %` (macOS) |
| 🟢 **RAM** | springGreen | `vm_stat`: active + wired + compressed (Linux: `/proc/meminfo`) |
| 🟡 **Time** · 🌸 **Date** | carpYellow · sakuraPink | system clock |

**Measured cost: ~3 ms per refresh** (`hyperfine`, macOS). The `sysctl`, `vm_stat` and `ioreg` reads
are launched in parallel and by absolute path.

<details>
<summary><b>🔥 The story: the bar cost 5.3 seconds per refresh</b></summary>

<br/>

When consumption was measured, this is what happened **every 5 seconds**:

| Script | Cost |
| :--- | ---: |
| `cpu_info.sh` (kanagawa theme) | **5064 ms** |
| custom metrics script | 226 ms |
| `ram_info.sh` (kanagawa theme) | 39 ms |
| **Total** | **~5329 ms** |

The kanagawa CPU script contains a `sleep` to sample a delta: it took **longer than the refresh
interval itself**, so the bar never finished before the next cycle. Roughly **one
core pinned at 100 %** to draw one line of text, and duplicated: kanagawa and the custom
script computed the same thing.

**Decisions that fixed it:**

- ❌ Dropped the theme's `cpu-usage` and `ram-usage` plugins (`home/tmux.conf` leaves a note about it).
- ❌ Dropped `top -l 1` (208 ms: it walks the whole process table).
- ✅ CPU comes from the **load average**, not sampled utilisation: sampling requires two reads separated
  by a `sleep`, which is exactly what cost seconds.
- ✅ GPU via `ioreg`, because `powermetrics` **requires superuser**.
- ✅ Afterwards, the computation moved to Go: no interpreter or shell to start on every refresh.

</details>

<details>
<summary><b>🎨 Bar design rules</b></summary>

<br/>

- **Colour identifies the metric; it is never the only carrier of information.** Every block carries its
  label and its value: it works in monochrome, in screenshots and for colour-blind users.
- **Contrast verified numerically**, not by eye (`internal/ui` palette tests).
- **Red threshold for values only.** A value above 85 % switches to `autumnRed`; the alert colour
  is reserved for what is genuinely an alert.
- **No Nerd Font glyphs.** ASCII only, so the row does not break without a patched typeface.
- **No background of its own.** `status-style bg=default` inherits the terminal's, so Ghostty's
  transparency is preserved.

The full rules live in `.agents/DESIGN.md`, which is kept local.

</details>

---

## 📂 File sidebar

A **yazi** pane at 30 % on the left, which inherits the window's directory. Shortcuts are in the table
above; the three ways in exist for a reason (see below).

### 🪟 Each tab, its own project

Each Ghostty tab opens **its own tmux session**: two projects in parallel without interfering with each
other, each with its own sidebar, directory and history.

> [!NOTE]
> If at startup there is a session **with no attached client**, it is reused: that is why closing a tab
> does not lose its work. A new session is only created when all of them are in use.

<details>
<summary><b>The bug that led to this: two tabs were the same tab</b></summary>

<br/>

Startup ran `tmux new-session -A -s main`, and that `-A` means "attach if it already exists". Each
tab was a different **client**, but both attached to the same session and **drew the same
window**: a `z japan-2027` in one moved the tree in the other. They were not two environments, they were one rendered
twice. The clue was in the bar itself: `main 1:zsh*` identical in both.

</details>

### 🔄 The tree follows your directory

Two mechanisms, on purpose:

```mermaid
flowchart LR
    A["cd / z"] --> B["zsh chpwd hook"]
    B -->|instant| D["ya emit-to · cd"]
    C["aval tmux sidebar-watch<br/>polls every 2 s"] -->|safety net| D
    D --> E["🌳 The tree moves"]
    style B fill:#98BB6C,color:#1F1F28
    style C fill:#7E9CD8,color:#1F1F28
    style E fill:#E6C384,color:#1F1F28
```

| Mechanism | Latency | Covers |
| :--- | :--- | :--- |
| zsh `chpwd` hook (`aval tmux sidebar-follow`) | Instant | Shells opened **after** installing it |
| `aval tmux sidebar-watch` | ≤ 2 s | **Everything else** |

> [!NOTE]
> The watcher exists because zsh hooks are **registered when the shell starts**: a shell opened before
> the hook was installed does not have it and would silently stop syncing. It only lives as long as the sidebar:
> it dies as soon as the pane, the marker or the tmux server disappears.

### 📄 Opening files

On `Enter`, `aval tmux open-file` opens the file in a **new tmux window** with **nano**.

<details>
<summary><b>Why a new window and not the work pane?</b></summary>

<br/>

Because whatever you have running where you were — a build, a REPL, an editor with unsaved changes — is **left
alone**: it receives no keystrokes and does not lose focus. When you close the editor, the window disappears and you are back
exactly where you were. The earlier design typed into the work pane with `send-keys` and had to
choose between three branches; all that complexity existed **only** because it wrote into a pane you might be
using.

</details>

<details>
<summary><b>Why nano and not <code>$EDITOR</code>?</b></summary>

<br/>

Because the requirement was to **close with `Ctrl+X`**, which is literally nano's exit key. And if the
file has unsaved changes, nano asks *"Save modified buffer?"*: the protection comes built in.
You can change it with `FILE_EDITOR`.

> ⚠️ **macOS detail:** `/usr/bin/nano` is Apple's **PICO** build, and tmux reports the process as
> `pico`, not `nano`. `aval tmux close-file` accepts both names; if it only handled `nano`, `Alt+w`
> would kill the editor without asking about changes.

</details>

<details>
<summary><b>How a file is closed without losing work</b></summary>

<br/>

1. **It only closes what the sidebar opened.** `open-file` marks its window with `@file_window`; `close-file`
   refuses any other. Deducing it from the window name or from what runs inside would have ended up
   closing real work.
2. **It asks the editor to quit, it does not kill it.** With nano it sends `Ctrl+X`; with vim, `:q`. If there are unsaved
   changes, the editor refuses and warns. Discarding unsaved work is never the shortcut's decision.

</details>

<details>
<summary><b>Why does the tree show no preview?</b></summary>

<br/>

The pane's configuration uses `ratio = [0, 1, 0]`: no parent column and no preview. At 60 columns, yazi's
default three-column layout truncates **every** name. `YAZI_CONFIG_HOME` **replaces**
`~/.config/yazi`, it does not merge with it, so the `opener` is duplicated on purpose — and a test fails if
the two copies diverge.

</details>

### ⚙️ Settings

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `SIDEBAR_CMD` | `yazi` | Program that runs in the pane |
| `SIDEBAR_WIDTH` | `30%` | Pane width |
| `SIDEBAR_CONFIG_HOME` | `~/.config/yazi-sidebar` | The pane's own yazi config |
| `FILE_EDITOR` | `nano` | Editor used when opening a file |
| `WATCH_INTERVAL` | `2` | Seconds between watcher checks |

### ⌨️ Why these shortcuts and not others

> [!CAUTION]
> **On a "Spanish - ISO" layout, `Option+E` is the dead key for the acute accent.** macOS consumes it
> to compose `á`/`é` and it **never reaches tmux**.

The original shortcut was `Alt+e` and it seemed to do nothing: the binding was registered and worked, but the
keypress never arrived. Project rule: **never bind `Option` + `e` / `i` / `u` / `n`.** That is why there are three
ways in: `Alt+t` (no collision), `prefix`+`e` (does not go through `Option`) and the **`[FILES]`** button (does not depend on the
keyboard).

---

## ⌨️ Moving between splits

The panes in a Ghostty window are **its own splits**, each with its own tmux session. Moving
between them is Ghostty's job: tmux never sees those keys.

| Shortcut | Action |
| :--- | :--- |
| `Cmd+Alt+H` `J` `K` `L` (or arrows) | Directional jump, without leaving the home row |
| `Cmd+[` · `Cmd+]` | Cycle through the splits in order |

> [!NOTE]
> **Ghostty has no "go to split N"**: `goto_split` only accepts directions and `previous`/`next`
> (`goto_split:1` returns `error.InvalidFormat`).

<details>
<summary><b>Why these keys and not others</b></summary>

<br/>

- **`Ctrl+H/J/K/L` is left free on purpose.** Ghostty receives keys **before** tmux, so binding them
  there would break `vim-tmux-navigator` inside every session.
- **`Cmd+H`, `Cmd+M` and `Cmd+Q` are left alone.** macOS uses them to hide, minimise and quit.

</details>

---

## 🗂️ Plan decks

aval's rule is that **nobody runs a plan they have not seen**. After an agent writes
`odd/tasks/<feature>.md` and before it executes it, the `aval-plan-deck` skill turns the plan
into a short PDF deck and the `plan-gate` hook keeps code edits closed until it exists.

| Step | What happens |
| :--- | :--- |
| 1 | The agent asks where to save the deck (`<project>/docs/decks/`, `~/Documents/aval/decks/<project>/` or a path you give) |
| 2 | It writes only content: a JSON spec of slides with a closed set of layouts (`aval deck example` prints one using all of them) |
| 3 | `aval deck build <spec> -o <pdf> --plan odd/tasks/<feature>.md --open` validates the spec, checks that no slide overflows, prints the PDF with the local Chromium-based browser and opens it |
| 4 | `--plan` records the deck for the plan's current sections; the gate opens |

**Layouts:** `cover`, `statement`, `cards`, `steps`, `timeline`, `checklist`, `compare`,
`groups`, `section`, `flow`, `tree`, `table`, `closing`. Tones carry meaning: `good` (new,
kept), `warn` (threshold, problem), `muted` (the old way, an alternative).

**The gate.** The active plan is the newest `odd/tasks/*.md` with an open `- [ ]` item,
changed in the last 72 hours. Its identity is its headings, so ticking boxes keeps the deck
valid and a new or renamed section asks for a new deck. Edits under `odd/` and to
`*.deck.json` are always allowed; the gate fails open on anything it cannot read. In a linked
git worktree, such as an agent's, the active plan and its deck come from the main checkout. Bypass
deliberately with `AVAL_PLAN_DECK_OFF=1`. Claude Code runs it as a PreToolUse hook; OpenCode
runs it through `config/opencode/plugin/plan-gate.ts`, which hands the same payload to the same
`aval hook plan-gate` binary before every edit, write and patch, so both agents share one rule
and one deck marker. Without the binary the plugin fails open.

**Browser.** `AVAL_CHROME` overrides the lookup (Chrome, Chromium, Brave, Edge). The brand
fonts are embedded; a deck needs no network. They are Space Grotesk and IBM Plex Sans, unmodified
from `google/fonts` under the SIL Open Font License 1.1; sources, versions and licences are in
[`internal/deck/assets/fonts/SOURCES.md`](../internal/deck/assets/fonts/SOURCES.md), and the
licences ship in every release archive.

## 🤖 Agents

### 🧩 Shared skills

`skills/` is linked **one by one** into `~/.claude/skills`, `~/.config/opencode/skills` and `~/.opencode/skills`,
so each skill exists exactly once. Skills from marketplaces and third-party packs are **not versioned**:
each tool reinstalls them on its own. Those that ship with a licence carry their attribution in
`skills/PROVENANCE.md` (a test fails if one is missing).

| Family | Skills |
| :--- | :--- |
| Discipline | `aval-plan-deck` · `aval-tdd` · `aval-skill-creator` |
| Git and delivery | `aval-work-units` · `aval-pr` |
| Environment | `aval-herdr` |

**Per-project skills.** Stack skills live in `catalog/skills/` (`react-19`, `typescript`,
`lightpanda-browser`, `docker-build-optimized`, `accessibility`) and are never installed
globally. To use one in a repo, link it and keep the link out of git:

```bash
mkdir -p <repo>/.claude/skills
ln -s <aval>/catalog/skills/react-19 <repo>/.claude/skills/react-19
echo '.claude/skills/react-19' >> <repo>/.git/info/exclude
```

<details>
<summary><b>The duplication had already diverged</b></summary>

<br/>

When skills were duplicated between Claude and OpenCode, two copies of the same skill measured the
PR budget with different rules (`PRs over 400 changed lines` versus `400 production lines` +
`Test files never count`). The concept was refined on one side and the other fell behind: exactly the failure a
single source eliminates.

</details>

<details>
<summary><b>What is NOT shared, and why</b></summary>

<br/>

`commands/` and `agents/` are specific to each tool: `agent:` and `subtask:` are OpenCode's own syntax and the
paths point to different places. They are the **adaptation layer** between each tool and the
shared skills.

</details>

### 📋 Per-tool configuration

| Path | Contents |
| :--- | :--- |
| `claude/CLAUDE.md`, `RTK.md`, `MCP-PER-PROJECT.md` | Global instructions: persona, strict TDD, plan deck |
| `claude/settings.json` | Permissions, hooks (`aval hook …`), plugins and marketplaces; not linked, applied by `aval sync` |
| `claude/agents/`, `commands/`, `lessons/` | Subagents, commands and on-demand lessons |
| `claude/themes/` | Custom colour themes, referenced as `custom:<file>` |
| `opencode/opencode.json`, `AGENTS.md`, `package.json` | Global configuration and instructions |
| `opencode/agents/`, `commands/`, `plugin(s)/`, `profiles/` | Adapters and extensions |
| `claude/plugins/aval-relay/` | The context relay mod (experimental, off by default), linked to `~/.claude/aval-relay` |

### 📝 Repo notes

`aval notes add <kind> <text> [--evidence <path>]` keeps a short fact about this repo that the
next session needs: `next` (where work stopped), `gotcha` (a trap) or `decision`. The notes
live in `.aval/notes.md`, ignored by git through `.aval/.gitignore`, and the session start
(`repo-profile`) shows them. They stay small on their own: a note is dropped when its evidence
path no longer exists, after 60 days, or when the file passes 25 entries or 2 KB (oldest
first). Text that looks like a secret is refused. `aval notes` lists them.

Notes hold facts about the repo; everything else (preferences, cross-project decisions) goes
to Engram.

### 🔁 Context relay (experimental)

When a Claude Code session compacts, the relay answers the compaction itself: an aval
capsule (objective, branch, recent requests, edited files) and the latest messages verbatim
replace the context, with no summariser call. It is **off by default** and only for Claude
Code on macOS and Linux.

```bash
aval relay enable    # AVAL_RELAY=1, the compaction window and the mod in your live settings
aval relay pause     # this repository answers passthrough until `aval relay resume`
aval relay disable   # removes exactly the keys enable added
aval relay status    # on or off, tier, reading source and error bound, pause, last relay
aval relay log       # every applied relay, tokens before and after (`--json` on both)
aval relay doctor    # mod loaded, window matches, slow SessionStart hooks; exit 1 on a finding
```

- `enable` sets `CLAUDE_CODE_AUTO_COMPACT_WINDOW` to the hard threshold (200,000 tokens by
  default, `AVAL_RELAY_HARD_TOKENS`) plus the 33,000-token buffer Claude Code keeps before its
  window (measured at a 100,000 window in spike #63). The repo settings never carry these keys.
- When the relay cannot answer, it falls down a ladder instead of failing:

  | Level | When | What happens |
  | --- | --- | --- |
  | 0 | the default | the mod replaces the context with the capsule and the latest messages |
  | 1 | aval missing, slower than 2 s or failing; a tail that would keep every message | Claude Code compacts natively, its summary steered by the capsule or a fixed text |
  | 2 | the mod does not load | `aval hook relay-precompact` steers the summary and `aval hook relay-sessionstart` adds the capsule after it |
  | 3 | the chain already holds 5 relays (`AVAL_RELAY_MAX_CHAIN`) | Claude Code compacts natively, then at the end of the turn the mod clears and opens a new session with the capsule |
  | 4 | everything above failed | native compaction at the window `enable` set |

  A pause, `AVAL_RELAY=0` or another brake lets Claude Code compact as it would without aval.
  Known limit of level 3: Claude Code runs the clear only after any prompt you have already
  queued. Such a prompt runs in the old session first; the capsule carries it only when it
  compacts again before the clear, so send nothing while a level 3 relay is pending.
  The level 2 hooks are in the settings `aval sync` installs and do nothing unless `AVAL_RELAY=1`.
- Other agents get a weaker relay through their own command hooks, `aval hook relay <agent> <event>`:
  aval notes the agent's own compaction and adds the capsule once after it, so it cannot steer the
  summary. `aval relay enable` writes those hook entries for each of Codex, Qwen Code, Gemini CLI,
  Cursor, Windsurf, Copilot and Kimi Code whose config directory exists, and `aval relay disable`
  removes them. The Claude Code part (the mod and its settings) applies only when `~/.claude`
  exists, and `enable` fails only when no supported agent is present; `aval sync` never turns the hooks on, and entries that are not aval's are left alone.
  Antigravity, Kiro and Trae have a hook dialect but no installer yet. Codex is verified against the
  real program (codex 0.155.1, spike C1); the others are not, so they stay at the floor tier, and
  `aval relay doctor` lists, as a limit and not a problem, that aval cannot compact before the agent does.
- Codex is the exception: while the relay is on, `aval relay enable` and `aval sync` write
  `model_auto_compact_token_limit` into `~/.codex/config.toml`, so Codex compacts at the relay's hard
  threshold for its default window (60% of 258400, 155040 tokens with the default policy;
  `AVAL_RELAY_HARD_TOKENS` moves it) and the capsule follows each compaction. The line carries an
  `# aval-relay` comment: that comment is how aval knows the value is its own. `aval relay disable`, or a
  sync with the relay off, removes only a line that has it. A `model_auto_compact_token_limit` you wrote
  yourself is never touched, and `aval relay doctor` lists it as information (exit 0).
- Agents that speak the Agent Client Protocol (opencode, Gemini CLI, Zed) relay through a new
  session instead of a mod:
  - `aval relay run [--task <text>] [--approve] -- <agent command...>` drives the agent
    headless. At the hard threshold it cancels the turn, waits for the agent to end it (it
    never leaves the old session mid-turn), opens a new session whose first prompt is the
    capsule and closes the old one. Permission requests are rejected unless `--approve`
    allows them once. Running jobs travel in the capsule and are not stopped. Each runtime has
    its own chain, `acp-<runtime>-<first session>`, with the same brakes as above.
  - `aval acp -- <agent command...>` is a proxy for an editor: the editor keeps one session
    id and the agent's session is replaced between two turns, with the capsule in front of the
    next request, and the editor gets an `_aval/relay` notification. What a client can rely on is
    in [acp-conversation.md](acp-conversation.md); no real agent has run a turn through it yet.
- Codex: `aval relay appserver [--sock <path>] [--thread <id>] [--text <capsule>] [--compact]`
  is a second client of a `codex app-server --listen unix://<path>`. With `--thread` it acts on
  the thread a `codex --remote` TUI owns: `--text` injects the capsule as a user message
  (`thread/inject_items`) and `--compact` starts a compaction (`thread/compact/start`). Without
  `--thread` it opens a new thread in the working directory.
  - An agent that sends no `usage_update` is measured from the text it streams.
- Each applied relay is one line of `~/.local/state/aval/relay/metrics.jsonl` (mode 0600),
  written when the mod first measures the new context; `status` and `log` read it.
  The format is stable (the relay simulator reads it): `at`, `session_id`, `trigger`,
  `action`, `source`, `tokens_before`, `tokens_after`, `floor` and `repo`. `trigger` is one
  of `boundary-commit`, `boundary-plan`, `auto-compact` or `manual-clear` (`cold-cache` is
  reserved and not written yet); the mod's own `relay` trigger and the `plugin` and `measure`
  records keep their names. Fields are only ever added, never renamed. Appending is one write
  with no config read. A relay line also carries, when measured: `relay_ms` (answer time),
  `install_ms` (answer to the first measure of the new context), `tier` (T0 replace, T1 steer,
  T2 new session), `freed_pct`, `capsule_tokens`, `tail_tokens`, and `cache_read_input_tokens`
  and `cache_creation_input_tokens` of the first request when the mod reports them (unverified
  on a live session). A refused relay carries `brake`. `aval relay log` shows them under each
  relay, with the relays and epochs per hour.
- Under Conductor (detected from `CONDUCTOR_WORKSPACE_PATH`, a name not yet checked on a live
  Conductor) the relay chain is keyed by the worktree path, so the epochs of one workspace
  share their brakes. `aval relay doctor` adds a `host` entry: the worktree check is `ok` or
  `missing`, and whether the hosted agent loads your plugins, hooks and MCP servers is
  `unknown`, which is never a finding.
- The estimator's learned ratio per model is `calibration.json` beside it, and `aval relay
  doctor` reports a `calibration-drift` finding when a ratio leaves the assumed 15% bound.
  Each native compaction updates the ratio of its model: the PreCompact hook compares the
  transcript estimate (first turn's tokens plus bytes divided by 1.75) with the last turn's
  exact tokens. Unverified on a live compaction.
- Post-relay quality: at PreCompact and SessionEnd the hook reads the transcript from its last
  relay boundary (a native compaction summary or a capsule message) and appends a
  `metrics.jsonl` line with trigger `quality` and a `quality` object: `calls` (the first 5 tool
  calls after it), `rereads` (Read of a file already read or edited) and `repeats` (a Bash command
  already run). `aval relay log` prints it. Unverified: what a mod replace leaves in the
  transcript; a session that ends right after a PreCompact can report the same boundary twice.
- `relay.note = on` (off by default; `aval config set relay.note on`, then `aval relay enable`
  again) opts in to a short handoff note written by the model before a boundary clear.
  `enable` copies the setting to `AVAL_RELAY_NOTE=1` in the live Claude Code settings, because
  hooks never read the config. With it, `aval relay boundary` adds `note_prompt` to a `clear`
  answer (and only to a clear, and not at 95% of the rate limit or more), and
  `aval relay note` stores the note under `relay/notes/<epoch>.json` (at most 300 words,
  skipped when the transcript moved more than 20k tokens, never a failure). The next
  `aval relay compact` of that epoch adds a fresh note to its capsule as a `## Note`
  section; with no note, or a stale one, the capsule is unchanged. Each request
  leaves one `metrics.jsonl` line with `trigger` `note` and a `note` object: `state`
  (`ready`, `failed` or `skipped:<reason>`), `cost_usd`, `latency_ms`, `cache_read_input_tokens`
  and `cache_creation_input_tokens`. On a `note_prompt` the mod calls `$.model.fork` before the
  clear, never waits for it and gives it 90 s; a fork that blocks, fails or comes back unanswered
  leaves the clear untouched and is reported as `failed`. The note is unverified on a live session.
- After that first measure the mod starts `aval relay notify`, without waiting for it: a
  notification such as `Relayed 201k → 38k` through osascript on macOS, notify-send on
  Linux (an OSC 9 terminal sequence without it), or a PowerShell toast on Windows and WSL.
  The text is always an argument or an environment value, never part of a script; a
  notifier that fails or hangs (3 s) never touches the relay. `AVAL_RELAY_NOTIFY=0` turns it off.
- `aval statusline` shows `relay N`: the relays of the repository in the last 12 hours. It
  counts per repository, not per session (the mods API gives no session id the status line
  also sees), and adds nothing when there is no relay state.
- What is not proven yet: the trigger at a turn boundary and on a cold cache, subagents,
  Windows, and any saving in cost. The plan and the open probes are in `odd/tasks/relay.md`.

### 🧱 The relay floor: any runtime with MCP (experimental)

A runtime that cannot replace its own context still gets a cooperative relay (tier T3: one
action from you). It needs only an MCP server and a rules file:

- `aval relay mcp` is a stdio MCP server (register it in the runtime's MCP config as the
  command `aval` with the arguments `relay mcp`). Tools: `relay_status`, `relay_checkpoint`,
  `relay_resume`, `relay_ledger`, and the jobs below. Every result ends with `relay: due` or
  `relay: ok`. One chain per working tree (`AVAL_RELAY_CHAIN` names another), and a handoff is
  adopted by the first chat that resumes it. Its context reading is a heuristic (the server's
  own traffic), with an error bound of 50%.
- `aval relay resume --print` prints the newest handoff as a prompt to paste into a chat that
  cannot call the tools, which is also the whole relay when MCP is blocked (tier T4).
- `config/shared/relay-rules.tmpl` is the one template of the rules block. `aval rules sync`
  writes it between `<!-- aval:relay:begin -->` and `<!-- aval:relay:end -->` in each runtime's
  rules file (OpenCode's `AGENTS.md` today), sized by tier: nothing at T0, two lines at T1 and
  T2, the full protocol at T3, a pointer at T4. `aval rules sync --check` reports a drift and
  exits 1; text outside the markers is never touched.
- `aval job run -- <command>` starts a durable job: a detached supervisor keeps the command
  running after the chat, the relay or the runtime ends. `aval job status|tail|attach|kill <id>`
  and `aval job list [--json]` follow it; `tail` returns what this working tree's chain has not
  read yet, with secrets masked. The same five operations are the MCP tools `job_run`,
  `job_status`, `job_tail`, `job_kill` and `job_list`. Jobs live under
  `$XDG_STATE_HOME/aval/jobs`. Unverified: the Windows detach flags (no Windows host was
  available).

---

## 🐚 Shell and tools

> [!TIP]
> **`bat`, `zoxide`, `fzf` and `eza` have no configuration file of their own.** All of their tuning lives in
> `~/.zshrc`, which is why that file is versioned. `atuin`, `gh` and `git` do have files and are kept separately.

| Tool | Where its configuration lives |
| :--- | :--- |
| `zoxide` | `~/.zshrc` → `eval "$(zoxide init zsh)"` |
| `fzf` | `~/.zshrc` → `eval "$(fzf --zsh)"` + `FZF_DEFAULT_COMMAND` |
| `bat` · `eza` | `~/.zshrc` → aliases and `LS_COLORS` |
| `atuin` | `config/atuin/config.toml` |
| `delta` | `home/gitconfig` → pager and `diffFilter` |
| `git` | `home/gitconfig` + `config/git/ignore` |

<details>
<summary><b>Shell hygiene: what was cleaned up and why</b></summary>

<br/>

| Problem | Effect | Fix |
| :--- | :--- | :--- |
| One tool's `export PATH` **6 times** | Re-evaluated on every startup | Reduced to one |
| `$HOME/.cargo/bin` twice on the same line | Noise in `PATH` | Deduplicated |
| Variable pointing to another person's `$HOME` | Inherited from a copied config; nobody read it | Removed |
| `delta` installed but not configured | git was not using it | Wired up as the pager |
| Nested shells stacking `PATH` | Ghostty → tmux → zsh, each level prepends | `typeset -U path` |

`typeset -U path` is the key piece: declaring each entry once in the file is not enough, because each
`export` prepends to the inherited `PATH`, which already contained it. One test checks at **runtime** that an
interactive shell has no repeated entries, and another that startup fits in 80 ms.

</details>

---

## 🔐 Secrets

> [!IMPORTANT]
> **No credential lives in this repository.** They are loaded from `~/.config/zsh/secrets.zsh` (mode `600`,
> outside git), through a guarded `source` that does not break the shell if the file does not exist.

```zsh
# ~/.zshrc
[ -r "$HOME/.config/zsh/secrets.zsh" ] && source "$HOME/.config/zsh/secrets.zsh"
```

### 🔌 MCP servers

`aval mcp` lists the MCP servers Claude Code can load for the current repository: user, local (per project), project
(`.mcp.json`) and claude.ai connectors. Each row shows scope, state, the always-on cost in tokens and the calls in
the last 30 days. Env and header values are never printed.

| Command | What it does |
| :--- | :--- |
| `aval mcp [--json]` | The list. Needs no server to start (about 30 ms). |
| `aval mcp --probe` | Starts each enabled server once (5 s cap, 4 at a time) and counts its tool list. Cached in `~/.cache/aval/mcp-cost.json` by definition hash, so a changed server is measured again. |
| `aval mcp --recommend` | Enabled servers with a known cost and no calls in 30 days, biggest saving first. |
| `aval mcp off\|on <name>` | Edits only the project's switched-off list in `~/.claude.json` (backup `.aval-mcp.bak`, atomic write, repeatable). Connectors are managed in claude.ai. |

Tokens are an estimate (bytes of the instructions and tool list divided by 4), not a tokenizer count. Claude Code
reads the switch-off list at start: restart it after `off` or `on`.

### 🎚️ Hook profiles

`AVAL_HOOK_PROFILE` chooses how many hooks run. Unset means `strict`.

| Profile | Hooks that run |
| :--- | :--- |
| `minimal` | `guard`, `lessons` |
| `standard` | adds `rtk-rewrite`, `secrets-wrap`, `fmt` |
| `strict` (default) | adds `done-gate` |

The guard runs under every profile. Safety gates outside this table (`rate-guard`, `plan-gate`, `pre-push`) and
the session plumbing (`repo-profile`, `relay-*`) always run. A hook the profile turns off exits 0 and prints one
line on stderr, so it never disappears silently. An unknown value runs as `strict` and warns.
Below `strict`, `aval doctor` warns and lists the inactive hooks, the session start says so, and `aval budget`
reports the profile and measures only the active hooks.

### ✅ Done gate

On `Stop`, `aval hook done-gate` checks the code before the agent says "done". At the start of each turn
`aval hook done-gate mark` (UserPromptSubmit) saves HEAD and a hash of every dirty file. At Stop the gate takes the
code files that changed since then, including commits made in the turn. Docs, JSON and other config never count.
It runs only what covers those files:

| Repo | Checks |
| :--- | :--- |
| Go (`go.mod`) | `go vet` and `go test` on the changed packages only |
| TypeScript (`package.json`) | `tsc --noEmit` when there is a `tsconfig.json`, then `vitest related` or `jest --findRelatedTests` |
| Python | `pytest` on the changed test files |

A failure blocks once, with the failing lines (test names first), cut to 40 lines. With `stop_hook_active` set it
always lets the stop go. A repo with nothing to run is never blocked. The total budget is 90 s
(`AVAL_DONE_GATE_BUDGET`, in seconds); past it the gate does not block and warns that the check was partial.
It runs under the `strict` profile only (see Hook profiles).

### 🛡️ Automatic guard

`tests/secrets_test.go` runs **gitleaks** on every run and verifies:

- ✅ The working tree and the **entire history** are clean.
- ✅ A planted credential **is detected**: a detector nobody has ever seen detect anything is decoration.

<details>
<summary><b>Why this guard exists: a token reached GitHub</b></summary>

<br/>

`ENGRAM_CLOUD_TOKEN` was committed verbatim in `opencode.json` and published. The sweep that had
declared the file clean searched for `token` **as a standalone word** before `:` or `=`; the key was called
`ENGRAM_CLOUD_TOKEN`, so the pattern never touched it.

**Remediation, in this order:**

1. 🔄 Token **rotated** first (GitHub keeps orphaned objects for a while; rotating matters more than rewriting).
2. 💾 Backup with `git bundle`.
3. 🔧 Value replaced with `{env:ENGRAM_CLOUD_TOKEN}`, opencode's native syntax.
4. 🧹 `git filter-repo --replace-text` over the whole history + `push --force`.
5. ✅ `gitleaks`: 18 commits scanned, 0 findings.

**Lessons that stayed in the tests:**

- `gitleaks` detected **only 2 of the 4** secret-bearing lines in `.zshrc`. The suite combines it with explicit
  patterns instead of trusting a single detector.
- The canary is generated **at runtime** with `crypto/rand`. Written literally in the file, the guard itself
  would detect it and mark the repo as dirty forever.

</details>

### Heavy jobs, one at a time

Several agents that build and test at once can use up the memory of a laptop, and macOS then ends the whole
graphical session. Three parts prevent it:

- `aval heavy run -- <command>` waits for its turn (one job at a time per user), runs the command at low
  priority and returns its exit code. It sets `VITEST_MAX_WORKERS=2` and `TURBO_CONCURRENCY=1` unless you set
  them, and turns the Gradle daemon off. jest reads no variable and turbo's strict mode hides them from its
  tasks, so put `maxWorkers` in the repository's own config. The job gets no standard input.
- `aval heavy install` starts the watchdog, the LaunchAgent `dev.aval.heavy-watch`. Every 3 seconds it adds up
  the build and test processes; over 40 % of the RAM, or with less than 20 % of memory available, it ends the
  heaviest tree with SIGKILL. It ends only known build and test tools (jest, vitest, turbo, Next, Gradle, Go,
  Cargo...), dev servers included; browsers, agents, terminals and containers never match.
- The guard rule `heavy-job` sends agents to the queue. One test file and dev servers need no queue. A
  heavy command inside a script is not seen by the guard; the watchdog still counts it.

`aval heavy status` shows who holds the queue, the memory and the last tree that was ended. To remove it:
`launchctl bootout gui/$(id -u)/dev.aval.heavy-watch`, then delete the plist in `~/Library/LaunchAgents`.

### 🚫 Deliberately outside the repository

| Path | Reason |
| :--- | :--- |
| `~/.config/zsh/secrets.zsh` · `~/.claude/.credentials.json` · `~/.local/share/opencode/auth.json`, `mcp-auth.json` | 🔑 Credentials |
| `~/.config/gh/hosts.yml` | 👤 Identifies the account; gh uses the keyring |
| `~/.claude/projects`, `history.jsonl`, `file-history` · `~/.local/share/opencode/opencode.db` | 💾 History (GBs) |
| `~/.claude/settings.local.json` | 💻 Permissions for one specific machine |
| `.agents/` | 📓 Design notes, local only |
| `node_modules`, `*.bak` | ♻️ Regenerable |

---

## 🧪 Tests

```sh
go test ./...                      # everything; tests that need a missing tool are skipped
go test -short ./...               # fast subset (skips the slow end-to-end tests)
aval dev check                     # everything CI runs, in CI's order, with its pinned tools
node --test npm/cli/lib/*.test.js  # npm packaging
AVAL_LIVE_CHECKS=1 go test ./tests # plus checks against this machine
```

Measured on macOS with the `Brewfile` tools installed (counts tests and subtests):

| Command | Result | Time |
| :--- | :--- | ---: |
| `go test ./...` | 33 packages ok · 730 pass · 0 fail · 4 skipped | ~17 s |
| `go test -short ./...` | 33 packages ok · 679 pass · 0 fail · 39 skipped | ~12 s |
| `node --test npm/cli/lib/*.test.js` | 13 pass · 0 fail | 0.15 s |

**What each layer covers.** Unit tests live next to their code in `cmd/` and `internal/`
(`internal/term/tmux/e2e` spins up an isolated tmux server). `tests/` is a single integration package:
secrets and company material in tree and history, manifest versus the compiled binary, installer,
startup under launchd's minimal `PATH`, Ghostty keys, zsh hygiene and startup, agent hooks,
context budget, and the README itself (content-addressed images, links, leaks).

**Tools that enable tests.** Without `tmux`, `zsh`, `gitleaks`, `git`, `node`, `bun`, `atuin`, `zoxide`,
`fzf`, `delta`, `hyperfine` or `go`, the tests that use them are **skipped** instead of failing; install them
(`brew bundle --file=Brewfile`) so they run. `AVAL_LIVE_CHECKS=1` enables the few that read the real
`$HOME` (live settings and the secrets file); they are skipped by default because they depend on the machine. The `aval shot` render tests (build tag `browser`) need an installed Chrome, Brave, Edge or Chromium and run locally.

> [!NOTE]
> The install tests use `t.TempDir()` for both the repo and `$HOME`, and the tmux ones use an isolated server
> (`tmux -L`): none of them touches your session or your real configuration.

<details>
<summary><b>🎓 Lessons learned: tests that lied</b></summary>

<br/>

Several tests exist because an earlier check **passed green while the failure was still there**:

| Pattern | What happened | Fix |
| :--- | :--- | :--- |
| Searching for `leaks found` | `gitleaks` prints **`no leaks found`** on success: it contains the searched string | Judge by **exit code** |
| `rg "Ctrl+X"` | `+` is a regex metacharacter: it searched for `Ctrl`, `Ctrll`… | Literal search (`-F`) |
| `sleep 600` as a yazi stand-in | `/bin/sleep` resolves under **any** `PATH`, erasing the property it claimed to test | Use the real binary |
| `EDITOR=cat` when verifying | `cat` exits instantly: the window was created and closed itself | Use an editor that blocks |
| Reading the source code | It checked what the code **says**, not what it **does** | Behavioural assertions |
| Comparing two runs with live data | `23%` vs `9%` gave `NN%` vs `N%` | Collapse variable-length values |
| Counting processes by name | `pgrep -f` also counted the **test process itself**, which carries that name | Exclude itself |
| Fixed `sleep` after `kill-server` | `kill-server` only **starts** the shutdown: under load, the next `new-session` landed on a dying server that deleted the socket and took the new session with it | A **dedicated socket** per block |

The rule that sums it all up: **a test that asserts absence passes by default.** If you do not mutate it to watch it fail, you
do not know whether it is any good. Several of these were verified by deliberately reintroducing the bug.

</details>

---

## 🧭 Principles

- **A single Go binary.** The project's own logic is Go. No shell or Python of its own, except the zsh dotfiles
  (`home/`) and the 3-line `.githooks/pre-push` shim, because git requires an executable.
- **Declarative manifest.** `install.manifest` says what is installed and where; the code reads data.
- **No vendored upstream.** Dependencies are Go modules, not copied trees.
- **Small surface.** Deleting code is preferred over adding flags.

To contribute: [CONTRIBUTING.md](../CONTRIBUTING.md) (issue first, strict TDD, conventional commits).
[MIT](../LICENSE) licence. Vulnerabilities: [SECURITY.md](../SECURITY.md).

---

<div align="center">

**Built by measuring before opining.**

<sub>Every decision in this repository is documented with the data that prompted it.</sub>

</div>
