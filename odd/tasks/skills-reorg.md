# Skills reorg: a lean harness set with one naming convention

Why: after harness-slimming the owner reviewed the remaining skills. The harness keeps
only skills about how the agent works, whatever the stack, project or machine. Stack
skills are installed per project, machine tooling lives in the private layer, and every
skill aval owns follows one name pattern.

Decisions (owner, 2026-12-02):
- Delete `pdf-report` and `readme-portal`. `aval pdf init` and `internal/docs/pdfreport`
  stay.
- `cognitive-doc-design` + `readme-guardian` become one docs lesson; the essentials of
  `accessibility` join the frontend lesson.
- `issue-creation-pro`, `branch-pr`, `prs-pro`, `work-unit-commits`, `chained-pr`
  collapse into two lean skills: `aval-work-units` (commits as reviewable units, chained
  PRs over 400 lines) and `aval-pr` (issue, branch, PR).
- Issues and PRs are specs written for agents first: the simplest, lightest and fastest
  form an agent can act on. Fixed sections (goal, scope, acceptance criteria, files,
  test plan, out of scope), labels an agent can filter on (type, area, size, status), no
  prose an agent must interpret; a diagram only when it removes ambiguity.
- Per project only, never global: `react-19`, `typescript`, `lightpanda-browser`,
  `docker-build-optimized`, the full `accessibility` audit. Third-party skills are only
  ever installed per project, never in the harness.
- Private layer: `kiri-docker`, `kiri-health`, `docker-space-optimizer`,
  `mac-disk-cleanup`.
- `herdr` stays for now; it goes once aval has its own desktop and core.
- Names: distributed skills are `aval-<name>` (`aval-tdd`, `aval-work-units`, `aval-pr`,
  `aval-plan-deck`, `aval-skill-creator`, `aval-herdr`); the repo's own dev skills in
  `.claude/skills` are `aval-dev-*`.
- `strict-tdd` content already follows hagaharness testing and archsieve (harness-slimming
  T3); here it is only renamed.

Branch: `feat/skills-reorg`, stacked on `feat/harness-slimming` (PR #157). Commit per
task, never push.

Out of scope: skills paired with hooks (light, agnostic, modular), own issue; aval memory
(#7); removing `herdr`.

## T1 Delete pdf-report and readme-portal
- [x] Remove both skill dirs; `deps.manifest` used_by drops the skill; guide skill table,
  tests and PROVENANCE follow. No new test (deletion).

## T2 Rules instead of skills
- [x] RED: lessons test: a Markdown edit injects the docs lesson
- [x] GREEN: `config/claude/lessons/docs.md` from cognitive-doc-design + readme-guardian;
  accessibility essentials (keyboard, focus, contrast, labels, reduced motion) into
  `frontend-ux.md`; delete cognitive-doc-design and readme-guardian

## T3 Per-project catalog
- [x] RED: install test: nothing under `catalog/skills` is fanned out globally
- [x] GREEN: move react-19, typescript, lightpanda-browser, docker-build-optimized,
  accessibility to `catalog/skills/`; lessons that say "load the X skill" point to the
  per-project install (symlink into `<repo>/.claude/skills` + `.git/info/exclude`)

## T4 Private layer
- [x] Move kiri-docker, kiri-health, docker-space-optimizer, mac-disk-cleanup to
  `~/.config/aval/private/skills` (keep the owner's uncommitted `targets.md` change);
  drop them and their tests from the repo

## T5 aval-work-units and aval-pr
- [x] Write both (target ~60 and ~80 lines), delete the five they replace; distributed
  skills test lists the new set
- [x] `aval-pr` ships the agent-first issue and PR spec templates and the label set
  (type, area, size, status)

## T6 Rename to aval-*
- [x] RED: distributed skills test: every dir under `skills/` starts with `aval-` and
  every dir under `.claude/skills` with `aval-dev-`
- [x] GREEN: rename strict-tdd, plan-deck, skill-creator, herdr and the five dev skills;
  update AGENTS.md, config/claude/CLAUDE.md, opencode AGENTS.md, plan-gate text, lessons,
  docs and every other reference (`rg` for each old name must come back empty outside
  CHANGELOG and odd/)

## T7 Local cleanup (outside the repo)
- [ ] Back up then delete third-party skills: ~/.agents/skills and the third-party
  entries in ~/.claude/skills (brainstorming, impeccable, ui-craft,
  ui-craft-dense-dashboard, transitions-dev, video-shotcraft, logo-design, clerk-cli,
  design-taste-frontend, redesign-existing-projects); private skills untouched
- [ ] `aval sync`, relink renamed skills, remove dangling links

## T8 Verify
- [ ] `gofmt -l .`, `go vet ./...`, `go test ./...`, `aval doctor`, `aval skills`
  before/after token count
