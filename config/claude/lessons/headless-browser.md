---
commands:
  - '(?i)playwright|puppeteer|lightpanda|chromium|--headless'
---
Lightpanda is the default headless browser for Playwright/Puppeteer (via CDP),
E2E flows, scraping and page reading. Its screenshots and PDFs ignore CSS and its
layout is approximate (measured 2026-11-21), so anything visual stays on a
Chromium browser; `aval shot` uses any installed one (Chrome, Brave, Edge). The
`lightpanda-browser` skill is per project: symlink aval's
`catalog/skills/lightpanda-browser` into `<repo>/.claude/skills` and list it in
`.git/info/exclude`.
