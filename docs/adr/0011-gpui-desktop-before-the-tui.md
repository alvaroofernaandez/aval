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

## Amendments

### 2026-12-10

The GPUI spike is a **go**. It ran as aval-desktop issue #3, which replaces
#20 here. Its record is aval-desktop ADR 0003
(`docs/adr/0003-gpui-pin-and-terminal-from-spike.md` in that repository).

A GPUI window drove one real core terminal over the core socket. It types
into the terminal, resizes it and scrolls back. The emulator is
`alacritty_terminal` 0.26.0 (Apache-2.0). The pin is `gpui-pre` 0.3.16 on
Rust 1.100.0.

Measurements were taken on a Mac16,1 (Apple M4) running macOS 26.5.1. The
build was release. Each value below is the median of three runs with the
window key.

| Measure | Value |
| --- | --- |
| key-to-paint p50 | 3.96 ms |
| key-to-paint p95 | 6.70 ms (go limit: 16 ms) |
| frame gaps over 33.3 ms during `yes` for 10 s | 0 (run 1 had 3) |
| draws per second during the flood | 175 |
| `cat` of a 100 MB file | 62.8 MiB/s |
| idle RSS with 1 terminal | 96 MiB |
| idle RSS with 8 terminals | 211 MiB |
| binary size | 10.9 MiB |

Core is not the cost: the echo of a key arrives in p50 0.2 ms.

The following were not run and stay open in the desktop repository:

- the Herdr comparison;
- the Linux and Windows builds.

Core gap G2 (#410) is still needed. A PTY starts at 0×0 and can only be
resized by typing `stty` into a shell.
