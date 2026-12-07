# 0012. The guard reads a layered policy with deny, ask and allow levels

Status: accepted (2026-12-07)

## Context

The guard (`internal/agent/guard`, `aval hook guard`) has one behaviour: a
rule that matches denies, and the only escape is an exact command in
`guard.allow` (ADR 0009, `internal/agent/guard/hook.go`). Users want to relax a
rule they trust, ask instead of deny, protect their own secret paths and share
a stricter policy with a team (issue #173, plan `odd/tasks/guard-secrets-policy.md`).

Constraints that stay: the hook is a hot path held to 10 ms (`guardBudget` in
`internal/agent/budget/guardbudget.go`; `aval bench` measured p95 6.6 to 10.6 ms
in #172), and `AGENTS.md` says hooks never load config (amended by ADR 0007 and
ADR 0009).

How the agents take an `ask`:

- Claude Code: a PreToolUse hook returns `hookSpecificOutput.permissionDecision`
  of `allow`, `deny`, `ask` or `defer`, and `deny` outranks `ask`
  (https://code.claude.com/docs/en/hooks, read through Context7 on 2026-12-07).
  The guard already writes this object for `deny`.
- OpenCode: `tool.execute.before` may modify the input or fail the call; the
  documented failure is the only way to stop it, and a separate `permission.ask`
  hook (`ctx.permission.hook("evaluate")` in the 2.x API) is not tied to a tool
  call from the plugin (https://github.com/anomalyco/opencode, plugin docs
  `effect.mdx` and `migrate-v1.mdx`, read through Context7 on 2026-12-07). The
  plugin `config/opencode/plugin/guard.ts` cannot ask.

## Decision

The guard reads two optional policy files, in `guard.policy` format, and merges
them over the built-in rules:

1. Built-in base: every rule is `deny`, as today.
2. Private global policy, `guard.policy` in the same folder as `guard.allow`
   (`$AVAL_PRIVATE_DIR`, else `~/.config/aval/private/`). It may tighten or
   relax.
3. Project policy, `.aval/guard.policy` in the repository, found by walking up
   from the payload's `cwd` to the folder holding `.git` with stats only, never
   `git`. It may only tighten: a stricter level wins, extra paths are added.

The file is a line format with no dependency, like `guard.allow`: `level RULE
deny|ask|allow`, `protect GLOB`, `#` comments. A rule id is one of the ids in
`ruleText`. `protect` adds paths to the existing `secret-read` rule (a pattern
with no slash matches a base name; a protected folder protects what is below
it). `allow` commands stay in `guard.allow`, read as ADR 0009 says, and a
project file has no way to allow anything.

A file that is unreadable or invalid is ignored whole, never partly applied, so
it can never relax; the deny or ask reason says which file was ignored. A
missing file is the normal case and costs one failed open.

`allow` skips a rule, so it cannot hide another rule in the same command. An
`ask` is reported only when no rule at `deny` also matches the command.

Output: a `deny` stays byte for byte as today. An `ask` is
`permissionDecision: "ask"` for Claude Code. The OpenCode plugin turns `ask`
into a thrown error whose reason says the level is ask and cannot be shown, so
there `ask` behaves as `deny`.

Reading: the policy is loaded the first time a decision needs it, not on every
call. That is when a rule matched, or when a file reader (`cat`, `head`, `grep`,
`<` ...) names a path that the extra protected paths must judge. A command
that is neither, such as `ls` or `go test`, still does no read, no stat and no
exec. `AGENTS.md` carries a dated amendment.

## Rejected alternatives

- **Read the policy on every Bash call.** A stat and a read for the many calls
  that no rule touches.
- **Let the project policy relax.** A cloned repository could switch the guard
  off for its own commands.
- **YAML or TOML.** A new dependency (`go.mod` has none for either) on a hot
  path, for a file of two directives.
- **JSON.** Stdlib, but a hand edit breaks on a comma and the file has no
  comments; people are meant to read it.
- **Ask in OpenCode through `permission.ask`.** Not reachable from a
  `tool.execute.before` plugin; an unverified path is not worth a silent allow.
- **Apply the valid lines of a broken file.** Which lines are valid depends on
  where the parser stops; failing closed is easier to explain.

## Consequences

- With no policy file nothing changes: tests `TestRunNoPolicyChangesNothing`,
  `TestRunExtraProtectedPaths` and the unchanged ADR 0009 tests pin it.
- `TestRunProjectPolicyCanOnlyTighten`, `TestRunInvalidPolicyNeverRelaxes`,
  `TestRunUnreadablePolicyNeverRelaxes` and `TestRunNeverReadsAPolicyWhenNothingNeedsIt`
  pin the layering and the hot path; `TestRunWithARealisticPolicyStaysUnderTheGuardBudget`
  holds a realistic policy to the 10 ms budget in process.
- A file reader now costs one stat per folder level up to the repository root
  (at most 64) and two file opens.
- A protected path is matched on the path as written, resolved against `cwd`;
  symlinks are not followed.
- The policy files are plain files an agent could edit with a redirect. The
  project one can only tighten; guarding the private one is the job of the
  `aval guard` write rule that follows this ADR.

## Amendments

### 2026-12-07

The rejected alternative "Read the policy on every Bash call" no longer holds
for the secrets manifest: the Bash rewrite hook walks up to `.git` and reads
`.aval/secrets.manifest` on every call, to wrap declared commands. The guard
policy itself is still loaded lazily as decided above. See
[ADR 0013](0013-rewrite-reads-the-secrets-manifest.md).
