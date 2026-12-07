# 0011. A GPUI desktop before the TUI

Status: accepted (2026-12-07)

## Context

The roadmap ships `aval core` in v0.6.0 (milestone 3, #11 to #14), the aval
TUI in v0.7.0 (milestone 4, #15 to #19) and the desktop app in v0.9.0
(milestone 5, #20 and #21). The desktop waits for the whole TUI: #21 is
blocked by #19, the migration that measures TUI parity and retires tmux, Herdr
and yazi.

The renderer spike #20 compares two options only: libghostty in a native
window through cgo, and xterm.js in a Wails or Tauri webview. Its own text
records that libghostty's "integration and API stability are uncertain".

ADR 0008 already puts the desktop in its own repository as a client of
`aval core` that speaks the versioned protocol and never links core, so the
desktop's language is not bound by ADR 0001 (Go only), which governs this
repository.

The owner wants to stop using the Herdr desktop app as soon as possible
(decision of 2026-12-07). Herdr's diff review is one of the features its
retirement would lose (#17).

## Decision

- **The desktop is built with GPUI**, the GPU-drawn Rust UI framework, in its
  own repository per ADR 0008. GPUI draws with Metal on macOS, DirectX 11 on
  Windows and wgpu on Linux (gpui.rs, checked 2026-12-07).
- **Order: core, then desktop, then TUI.** `aval core` ships in v0.4.0 and the
  desktop in v0.5.0, as the first client of the core protocol. The TUI moves to
  v0.9.0 and is built on the same core afterwards.
- **The desktop retires Herdr.** The agent list (#16), the diff review with
  line comments (#17) and the Herdr retirement (#19) move to the desktop
  milestone. tmux and yazi are retired with the TUI.
- **#20 becomes the GPUI spike**: a GPUI window that shows one core PTY,
  measured against Herdr, with a go or no-go. The terminal emulation library
  inside the window is that spike's decision.
- Milestone ids stay the same and only their titles change, so links to them
  keep working.

## Rejected alternatives

- **Core, TUI, then desktop (the previous order).** The Herdr desktop app
  stays in use until a full TUI ships and reaches parity first.
- **xterm.js in a Wails or Tauri webview.** It adds a webview to every window;
  the owner chose a native GPU-drawn UI.
- **libghostty in a native window through cgo.** The spike itself recorded
  its integration and API stability as uncertain (#20), and it covers the
  terminal only, not the rest of the window.

## Consequences

- The core protocol (#13) has a Rust client first, so the conformance suite
  that ADR 0008 places in this repository must not assume a Go client.
- This repository stays Go only; the Rust toolchain lives in the desktop
  repository.
- The TUI's issues (#15, #18, #47) no longer gate the desktop; the TUI reuses
  the core API that the desktop proved.
- Agent adapters, distribution and observability move two minors later
  (v0.6.x and v0.7.x); their scope does not change.
