# shot: `aval shot` renders and audits over CDP, in Go

Issue: #43 (v0.3.0 · 07). Closes #43.

Why: `shot.mjs` needs Node, Playwright and a pinned browser in a Go-native project. If the tool
cannot run, the render proof is never produced.

## Behaviour

- `aval shot <url|file.html> [--widths=390,768,1440] [--out=dir]` renders full-page PNGs into
  `.design/shots/<name>-<width>.png` of the project and audits each width: horizontal overflow
  (`scrollWidth` over the viewport), clipped text, overlapping controls. Exit 1 on any finding.
- `internal/design/shot` holds a minimal in-house WebSocket client (no dependency: handshake,
  masked text frames, fragmentation, ping), a CDP client over it, browser detection, launch, the
  embedded audit (`audit.js`, the single source of truth) and the run.
- Detection: `$AVAL_BROWSER`, then the known paths of Chrome, Brave, Edge and Chromium per OS. No
  browser: exit 1 with how to fix it, never a pass.
- Launch: `--headless=new --remote-debugging-port=0 --user-data-dir=<tmp>`, reads
  `DevToolsActivePort`. A browser that does not answer in time is killed and reaped; the temp
  profile is removed.
- `shotstop` tells the agent to run `aval shot`. `shot.mjs`, `verify_overflow.mjs` are removed
  and the design-pipeline docs point at `aval shot`.

## Tasks

- [x] **S1 websocket**: RED `TestWS_RoundTrip` against an in-test server (small, large, fragmented, ping).
- [x] **S2 cdp**: RED `TestClient_CallMatchesResponseByID` (ignores events, surfaces protocol errors).
- [x] **S3 detect**: RED `TestDetect_*` with simulated paths for the three OS and `$AVAL_BROWSER`.
- [x] **S4 launch**: RED `TestLaunch_KillsAHangingBrowser` with the test binary as fake browser.
- [x] **S5 run**: RED `TestRun_WritesOnePNGPerWidth` against a fake CDP browser, plus `browser`-tagged tests on real pages (clean, overflow, clipped, overlap).
- [x] **S6 CLI**: `aval shot`, i18n en/es, usage pinned, docs/cli.md, ARCHITECTURE row.
- [x] **S7 hook and removal**: shotstop message, delete the .mjs files, parity measured against `shot.mjs` first.

## Decisions

- In-house WebSocket (about 150 lines) instead of a dependency: no new module, no binary growth
  beyond a few KB. The cost table: coder/websocket adds a module to vendor for a client that only
  needs text frames to localhost.
- Parity with `shot.mjs` is measured by running both on the same pages before the deletion; the
  numbers go in the PR.

## Not in scope

PDF `render.mjs`, readme-portal scripts, downloading browsers, Lightpanda.
