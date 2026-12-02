---
triggers:
  - "**/*.{go,ts,tsx,js,jsx,mjs,py,rs,vue,svelte}"
---
TDD of what is necessary. Logic, risk (money, security, persisted data), a bug
fix or shared code: write the failing test first (it fails on an assertion),
then the minimum code, then refactor while green. Copy, config, wiring, renames
and deletions need no new test. Emit before implementation code:

    [tdd-gate]
    Runner: <go test | vitest | pytest | …>
    RED test: <path::name — what it asserts, why it fails now>

or `No test: <which case>`. Can't fill it honestly: don't write code yet.
