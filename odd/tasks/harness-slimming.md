# Harness slimming: lean code, necessary TDD, no design pipeline

Why: the owner audited what aval loads into every session (`aval skills`: ~110 skills,
~7200 fixed tokens) and wants the harness to carry only what every project needs.
Project-specific tools (SEO, deploy targets) belong to the project or the private layer,
not to the global harness. The design pipeline costs a blocking ack on every UI edit and
is retired; only the Laws of UX survive, as a frontend rule. Testing and code-writing
rules are rewritten around "only what is necessary".

Decisions (owner, 2026-12-02):
- Remove every skill and plugin with 0 calls in 30 days, except the owner's private ones
  (company, VPS and personal skills): those are the
  private layer of each user and are left alone. `engram-memory` stays (Engram is in use).
- Plugins `claude-seo-ai`, `claude-security`, `bencium-innovative-ux-designer` were
  uninstalled locally on 2026-12-02; the repo settings must stop declaring them.
  `session-report` (0 calls) goes too.
- Design pipeline: remove the skill, `aval design ack|gate`, the `design-gate` and
  `design-shot-stop` hooks and the BLOCKING rules. Keep `aval shot` as a standalone tool
  and `.agents/DESIGN.md` as aval's own TUI and CLI copy contract (ADR 0004 untouched).
  The contrast helper moves to `internal/ui` test helpers. ADR 0002 gets a dated amendment.
- `laws-of-ux` stops being a skill and becomes a frontend rule (lesson injected on
  frontend edits).
- `dokploy-deploy` is private and project-scoped: it leaves the global skills and is
  installed per repository that deploys to Dokploy.
- `strict-tdd` is rewritten as "TDD of what is necessary": RED first stays the iron law
  for behaviour with logic (branches, loops, parsers, money, security, persistence);
  trivial changes (copy, config, wiring, pure renames) need no test. Sources: the
  hagaharness testing skill (lowest level that catches the regression, avoid list,
  affected-only presubmit, full postsubmit) and the archsieve evidence method
  (`architecture-evidence`: evidence before abstractions; facts vs signals).
- Code-writing rules follow the ponytail methodology (MIT, analysed 2026-12-02, not
  installed or invoked), written in aval's own words: scope first, the ladder
  (needed? exists here? stdlib? installed dep? one line? minimum code), deletion beats
  addition, no speculative abstraction, never cut validation, error handling, security
  or accessibility, closing note of what was skipped. Review lenses adopt its order
  (correct, safe, holds under load, tested, fast, lean) and "no case, no finding".
- The four `review-*` agents drop the retired harness's binding protocol.

Out of scope: aval memory (#7, own plan), Codex and Gemini adapters (#10), uninstalling
the retired harness binary (owner action after this plan).

## T1 Unused plugins and skills
- [x] RED: tests/ guard that config/claude/settings.json declares none of the removed
      plugins and skills/ holds none of the removed skills
- [x] GREEN: drop claude-security, bencium (plugin + marketplace), session-report from
      config/claude/settings.json; delete skills/{repo-prep,design-refactor,tailwind-4,
      zod-4,ai-sdk-5,architecture-evidence}; update skills/PROVENANCE.md and tests
- [x] Local: remove ~/.agents skills owasp-security, clerk-{backend-api,custom-ui,setup,
      tanstack-patterns,webhooks}, high-end-visual-design, hallmark; plain dirs
      react-doctor, remotion-best-practices; dangling ~/.claude/skills links

## T2 Retire the design pipeline
- [x] RED: architecture and hook-profile tests expect no design/ack, design/hook,
      design/gate and no design-gate or design-shot-stop hook
- [x] GREEN: delete internal/design/{ack,hook,gate}, cmd/aval/design.go and its wiring,
      settings hook entries, hookprofile entries, i18n keys, deps.manifest uses,
      opencode design-gate plugin, skills/design-pipeline; move contrast helper to
      internal/ui tests; regenerate goldens and parity fixtures
- [x] Rules: AGENTS.md, config/claude/CLAUDE.md, config/opencode/AGENTS.md, lessons,
      design-reviewer and a11y-auditor agents; ADR 0002 dated amendment; README, docs

## T3 Laws of UX as a frontend rule
- [x] RED: lessons test: a frontend file edit injects the UX lesson
- [x] GREEN: config/claude/lessons/frontend-ux.md from skills/laws-of-ux; delete the skill

## T4 dokploy-deploy private and per repository
- [x] Move it out of ~/.claude/skills into the private layer
      (~/.config/aval/private/skills, not linked globally)
- [ ] Per repository, on demand as the owner names it: symlink it into
      <repo>/.claude/skills and list it in <repo>/.git/info/exclude

## T5 TDD of what is necessary
- [x] Rewrite skills/strict-tdd/SKILL.md (when a test is required, when not, levels,
      avoid list, affected then full, flake protocol, output contract)
- [x] Align .claude/skills/aval-testing and the TDD lines of config/claude/CLAUDE.md
      and AGENTS.md; tests/ that pin the rule text

## T6 Lean code rules
- [x] Shared block "Writing code" in config/claude/CLAUDE.md (synced to OpenCode by
      `aval rules sync`); PROVENANCE note crediting ponytail as inspiration
- [x] Rewrite review-{risk,readability,reliability,resilience} without the retired
      binding protocol, with the review order and "no case, no finding"

## T7 Ship
- [x] `gofmt -l .`, `go vet ./...`, `go test ./...`, `aval sync`, `aval doctor`,
      `aval skills` before and after (tokens: ~7215 → ~2971); CHANGELOG
      waits for the release section (per-version only)
