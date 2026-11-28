# hook-profiles: `AVAL_HOOK_PROFILE` minimal, standard, strict

Issue: #27 (v0.3.0 · 11). Closes #27. Unblocked by the guard (#24, merged).

## Behaviour

- `internal/agent/hookprofile` holds the table hook -> minimum profile and `Active(getenv)`.
  `strict` is the default; an unknown value falls back to `strict` and says so.
- Table (the seven hooks the issue names): `guard`, `lessons` are always on (minimal);
  `rtk-rewrite`, `fmt`, `design-gate` need standard; `done-gate`, `design-shot-stop` need strict.
- Hooks outside the table (`rate-guard`, `plan-gate`, `pre-push`, `repo-profile`, `relay-*`) are
  safety gates or plumbing and always run: a profile only relaxes the seven.
- `aval hook <name>` asks the table first. A hook that is off exits 0 doing nothing, with one line
  on stderr (`aval hook fmt: off under AVAL_HOOK_PROFILE=minimal`), so it never vanishes silently.
- Loud degradation: below strict, `aval doctor` warns (never fails) and lists the inactive hooks;
  the SessionStart context says so; `aval budget` reports the profile and measures only active hooks.
- Cost: reading one variable and a static table, under 1 ms (benchmark).

## Tasks

- [x] **P1 package**: RED `TestActive_DefaultsToStrict`; table, unknown value, guard invariant, benchmark.
- [x] **P2 hook gate**: RED a hook off under minimal prints its line and does nothing; guard still runs.
- [x] **P3 doctor**: check `hook-profile`, warn below strict, lists inactive hooks.
- [x] **P4 session start and budget**: the notice in the SessionStart context; budget skips inactive hooks and reports the profile.
- [x] **P5 docs**: guide, ARCHITECTURE row, model.md.

## Not in scope

Per-project profiles, changing what any hook does, a default below strict.
