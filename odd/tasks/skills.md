# skills: `aval skills` inventory, cost and usage, new, move, off and on

Issue: #44 (v0.3.0 · 13). Closes #44.

Why: every visible skill description is loaded in every session. Nobody knows what they cost or
which ones are used, and creating, moving or disabling one means copying folders and editing
JSON by hand. `aval budget` already reads `skillOverrides` but nothing manages them.

## Behaviour

- `internal/agent/skills` (a leaf): discovery in `~/.claude/skills`, the project's
  `.claude/skills` and installed plugins; scope, path, effective state from `skillOverrides`
  (project settings win over user settings); cost as `(runes(name) + runes(description) + 3) / 4`,
  the same unit as `aval budget`, a total and the most expensive first; usage as the count of
  `Skill` tool calls in the transcripts of the last 30 days.
- `aval skills [--json]` lists them. `--json` has stable keys and order.
- `aval skills new NAME [--project]` writes a template whose description carries a trigger; the
  name is validated (lowercase words and digits, hyphens) and unique across scopes; the result
  passes the same lint before the command returns.
- `aval skills move NAME --to project|global` copies the tree, verifies every file, backs the
  source up under `~/.aval-backup/skills/`, then removes it. A name already in the target is an
  error and nothing is touched.
- `aval skills off|on NAME [--project]` edits only `skillOverrides` in the `settings.json` of the
  scope, atomically, with a backup, and does nothing when already in that state.

## Tasks

- [ ] **K1 discovery and cost**: RED `TestDiscover_ScopesStateAndCost`.
- [ ] **K2 usage**: `TestCountCalls_Last30Days` on a transcript fixture.
- [ ] **K3 new and lint**: invalid and duplicate names fail.
- [ ] **K4 move**: collision, verify, backup.
- [ ] **K5 off and on**: only `skillOverrides` changes; idempotent.
- [ ] **K6 CLI**: `aval skills`, text pinned in `tests/messages_test.go`, golden, docs/cli.md, ARCHITECTURE.md row, design ack.
- [ ] **K7 cross-check**: the global-scope total equals the `skills` row of `aval budget` for the same set.

## Decisions

- `name-only` in `skillOverrides` is shown as that state. For the cost, only `off` removes a
  skill, exactly like `aval budget`, so the two totals match (K7); making both honour
  `name-only` is a separate change.
- Plugin skills are listed and counted but cannot be moved or switched by this command (the
  plugin owns them).

## Not in scope

A skill registry, editing skill content, automatic selection.
