# 0013. The Bash rewrite reads the secrets manifest on every call

Status: accepted (2026-12-07)

## Context

`aval secrets exec -- <cmd>` injects the keychain secrets that
`.aval/secrets.manifest` names into one command (ADR 0010,
`cmd/aval/secrets.go`). An agent has to remember the wrapper on every call
that needs them; when it forgets, the command runs without its secrets or the
agent goes looking for the values. Issue #180 asks for declared commands to be
wrapped automatically by a PreToolUse rewrite, like the rtk rewrite, within
the 10 ms budget of the guard (`guardBudget` in
`internal/agent/budget/guardbudget.go`).

Two recorded rules stand in the way. `AGENTS.md` says hooks and the statusline
never load config (amended by ADR 0007, 0009 and 0012). ADR 0012 rejected
"Read the policy on every Bash call" because of a stat and a read on calls that
no rule touches. Wrapping a declared command needs exactly that: whether a
command is declared is only known after reading the manifest.

How Claude Code takes a rewrite (https://code.claude.com/docs/en/hooks and
https://code.claude.com/docs/en/hooks-guide, read through Context7 on
2026-12-07):

- A PreToolUse hook returns `hookSpecificOutput.updatedInput`, which replaces
  the whole tool input. With no `permissionDecision` the rewritten input goes
  through the normal permission flow; `allow` would skip it.
- Matching hooks run in parallel. "When multiple PreToolUse hooks return
  updatedInput ... Claude Code doesn't merge the rewrites or guarantee which
  rewrite the tool runs with." So a second rewriting hook next to
  `aval hook rtk-rewrite` (`internal/agent/rtkhook`) would race it.

## Decision

A Bash rewrite hook reads the manifest on every Bash call:

1. The hook walks up from the payload's `cwd` to the folder holding `.git`
   with stats only, never `git`, the walk ADR 0012 uses for
   `.aval/guard.policy` (`secrets.ProjectRoot`). It reads
   `.aval/secrets.manifest` only when that file exists.
2. The manifest gains one line form: `run <command prefix>`. `VAR=NAME`
   lines, `# pending:` marks and comments read as before; a line such as
   `run=NAME` stays a `VAR=NAME` line.
3. A command whose leading words equal a declared prefix, word for word, is
   rewritten to `aval secrets exec -- <cmd>`. A command holding `;`, `&`, `|`,
   `$`, a backtick, `>`, `<` or a line break is never rewritten, because
   `aval secrets exec` runs argv, not a shell, and wrapping a compound command
   could inject into the wrong part. A command that already starts with
   `aval secrets exec` is left alone.
4. The output carries no `permissionDecision`, so Claude Code's own
   permission rules still apply to the rewritten command.
5. A missing, unreadable or invalid manifest rewrites nothing and the command
   runs as written. The guard (`aval hook guard`) keeps judging the command as
   the agent wrote it, and it does not deny the wrapped form either
   (`TestGuardDoesNotDenyTheWrappedForm`).

Two hook ids run this wrap (`internal/agent/rtkhook`):

- `aval hook secrets-wrap` does the wrap only and never starts rtk. It is the
  one aval registers for Bash in `config/claude/settings.json`, and it shares
  the guard's 10 ms budget.
- `aval hook rtk-rewrite` does the same wrap first and asks rtk only for a
  command it did not wrap, so the two rewrites share one hook output. It stays
  unregistered, as before this ADR.

Owner decision, 2026-12-07: register `secrets-wrap` and keep rtk off. Only
one of `secrets-wrap` and `rtk-rewrite` may be registered for Bash at a time:
both would return `updatedInput` for a declared command, and Claude Code would
run either rewrite. Whoever turns rtk on replaces `secrets-wrap` with
`rtk-rewrite`, which already does both.

OpenCode is left out: its `tool.execute.before` may change the arguments, but
none of the plugins in `config/opencode/plugin/` does, and it would need a new
plugin that starts aval on every bash call; issue #180 scopes out runtimes
without a rewrite.

`AGENTS.md` carries a dated amendment, and ADR 0012 an amendment that points
here.

Cost, measured with `aval bench --only hooks --runs 100` on an Apple Silicon
Mac, the binary built from this change (`go build`), 2026-12-07, with a load
average near 8 from other builds (an earlier run under heavier load measured
the guard itself at p95 15 ms):

| Target | p50 ms | p95 ms | max ms | budget |
| --- | --- | --- | --- | --- |
| `hook secrets-wrap (declared)`, manifest found, command wrapped | 4.82 | 5.97 | 7.71 | 10 ms |
| `hook secrets-wrap`, no manifest | 4.73 | 5.17 | 5.86 | 10 ms |
| `hook guard`, same run | 4.67 | 5.01 | 5.61 | 10 ms |

The two hooks run in parallel, so the wrap and the guard each stay under the
10 ms budget. A process start of aval alone is most of the cost: every hook in
the same run has a p50 between 4.6 and 4.9 ms.

## Rejected alternatives

- **No auto-inject: rely on the agent and the lesson from #186.** The lesson
  only reminds; an agent that forgets the wrapper runs the command without its
  secrets, which is what #180 is about.
- **Read the manifest only when the rtk rewrite fires.** Incomplete: rtk
  rewrites only the commands it knows: with rtk 0.35.0, `rtk rewrite
  "./release.sh v1"` and `rtk rewrite "terraform apply"` exit 1, so those
  declared commands would never be wrapped, and without rtk installed nothing
  would be.
- **Register `secrets-wrap` and `rtk-rewrite` together.** They would race on
  `updatedInput`, as the Claude Code docs above warn.
- **Register `rtk-rewrite` for the wrap.** It also turns on rtk, which costs
  two rtk processes for every command that is not declared: p95 28.6 ms with
  rtk 0.35.0 on PATH, over the generic 20 ms budget.
- **Wrap compound commands too.** `aval secrets exec` runs argv; a shell
  operator would either break the command or give the secrets to the wrong
  part of it.

## Consequences

- Every Bash call in Claude Code pays one stat per folder level up to the
  repository root and, when a manifest exists, one read: measured above.
- `TestWrap` (`internal/core/secrets/run_test.go`) holds the matching rules in
  a table; `TestRunHookRewriteWrapsADeclaredCommand` and
  `TestRunHookRewriteFailsSafe` (`cmd/aval/agent_hook_test.go`) hold both hook
  ids, `TestRunHookSecretsWrapNeverCallsRtk` holds that `secrets-wrap` starts
  no rtk, and `TestRunWrapsADeclaredCommandWithoutRtk`
  (`internal/agent/rtkhook`) the single hook output of `rtk-rewrite`.
- `aval bench --only hooks` measures `hook secrets-wrap` and, in a seeded
  repository (`budget.SeedBenchRepo`), `hook secrets-wrap (declared)`, both
  against the guard's 10 ms budget; `aval budget` gives `secrets-wrap` the
  same budget.
- Under `AVAL_HOOK_PROFILE=minimal` both hook ids are off, and so is the wrap.
- A user who also registers rtk's own Claude Code hook has two rewriting hooks
  again; that setup is outside aval.

## Amendments

### 2026-12-07

Issue #184 adds environments to the manifest: a `dev:` or `prod:` prefix
limits a `VAR=NAME` entry to that environment, and a line with no prefix
stays in every environment (`internal/core/secrets/env.go`,
`TestFormatManifestWithoutEnvironmentsIsUnchanged`). A `run` line takes no
prefix. Point 3 of the decision is unchanged: a declared command is wrapped
as `aval secrets exec --`, which runs in `dev`, and the hook never wraps in
`prod`. `aval secrets exec --env prod` is always typed explicitly, and the
guard rule `secrets-prod` asks before it by default
(`internal/agent/guard/prod_test.go`).
