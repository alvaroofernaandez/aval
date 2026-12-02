---
triggers:
  - "**/*.{tsx,jsx,vue,svelte,astro,html,css,scss}"
---
Frontend rule. Laws of UX as numbers: Hick/Miller 5-7 choices; Fitts targets
>= 44x44 px; Doherty feedback < 400 ms; Von Restorff one accent; Postel loose
input, precise errors; Jakob familiar patterns. Table:
~/.claude/lessons/reference/laws-of-ux.md
Accessibility: everything works by keyboard; visible `:focus-visible`; text
contrast >= 4.5:1; every control has a label (ARIA only when no native
element fits); touch targets >= 44 px; honour `prefers-reduced-motion`.
