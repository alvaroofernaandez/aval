# 0016. RTK and code-review-graph stay behind ports

Status: accepted (2026-12-07)

## Context

Two outside tools shape what the agent sees. RTK filters command output: the
hook `aval hook rtk-rewrite` (`internal/agent/rtkhook`) asks `rtk rewrite` for
the command to run instead. code-review-graph maps what a change touches and
is configured as an MCP server (`config/claude/MCP-PER-PROJECT.md`). Issue #6
asks for a port for each, a measurement of what they save and cost, and a
decision to absorb, keep or drop, taken with the issue's own tree: on the hot
path? small and stable logic? significant measured savings?

`internal/agent/contextport` now holds the ports (`OutputFilter`,
`CodeGraph`), their adapters (`RTK`, `CRG`, `Passthrough`, `GraphPassthrough`)
and a contract suite per port. `aval bench context` measures the filter over a
fixed corpus in a seeded temporary repository, under a throwaway HOME so rtk's
history database is never the user's.

## Decision

Keep both tools as adapters. Absorb and drop neither.

Measured on 2026-12-07 on an Apple Silicon Mac with rtk 0.35.0 and
code-review-graph 2.2.2, while the machine was busy (load average 17 to 19, so
every latency below is inflated and only the bytes are exact):

| Command (7-command corpus) | Raw bytes | Filtered bytes | Saved |
| --- | --- | --- | --- |
| `ls -la` | 822 | 68 | 91.7% |
| `git status` | 312 | 40 | 87.2% |
| `git log -n 30` | 635 | 206 to 211 | 66.8% to 67.6% |
| `find . -name '*.go' ...` | 426 | 103 | 75.8% |
| `git diff HEAD~3` | 27280 | 25076 | 8.1% |
| `grep -rn func . --include=*.go` | 59006 | 59006 | 0% |
| `cat main.go` | 1445 | 1445 | 0% |

Over three runs of 15, the raw command took 9.7 to 24.1 ms (median) and the
same command through rtk took 24.9 to 66.2 ms: the rtk path costs one more
process for `rtk rewrite` and one for the filter. The corpus is small and
synthetic; it measures bytes and latency only, never the quality of the agent's
answer.

RTK, by the issue's tree:

- On the hot path: yes, through the rewrite hook.
- Small and stable logic: no. `rtk --help` lists dozens of per-tool filters
  (git, gh, cargo, pytest, docker, kubectl and more) that change with those
  tools. Absorbing them is a standing maintenance cost, so the answer is to
  keep the adapter. Where RTK has no filter (`grep`, `cat`) it saves nothing,
  and `rtk rewrite` already returns "no equivalent" there.

code-review-graph:

- On the hot path: no. `detect-changes` took a median 145 ms (a diff with
  changes) and 207 ms (a clean diff) on the busy machine, over a two-file repo,
  far over any hook budget. The agent reaches it through MCP, not a hook. Keep.
- Its command line has no reference query, so `CodeGraph` exposes `Impact`
  only. A reference query would mean speaking its MCP server, which is out of
  scope here.

Rules that follow:

- The hook asks `contextport.Select`, which returns `RTK` when rtk is on PATH
  and `Passthrough` when it is not. A missing tool is no error and no block.
- Every `OutputFilter` adapter passes `RunFilterContract` (never more bytes
  than the raw run, a command with no equivalent unchanged, stderr kept) and
  every `CodeGraph` adapter passes `RunGraphContract`.
- Tests that start the real tools give them a temporary HOME and skip when the
  tool is absent.

## Rejected alternatives

- **Absorb RTK into Go.** The logic is a registry of per-tool filters owned by
  another project. The measured savings are real but the maintenance would be
  ours.
- **Drop RTK.** Four of seven corpus commands lost 67% to 92% of their bytes.
- **Absorb or drop code-review-graph.** It is off the hot path and nothing in
  this issue measures what its answers are worth to the agent.
- **A graph port with reference queries.** The CLI cannot answer them; the MCP
  server can, and the per-project MCP model is not changed here.

## Consequences

- Hook cost. `aval hook rtk-rewrite` asks `rtk --version` and then
  `rtk rewrite`. On the busy machine a median of 33.6 ms (fastest 25.8 ms) with
  real rtk against 10.1 ms without it, measured over 20 runs each. So the 20 ms
  budget of the issue is met by the passthrough adapter and, in
  `TestRunHookRtkRewriteStaysUnder20ms`, by the hook with a trivial stand-in
  for rtk. It is not demonstrated with the real rtk, on a busy or an idle
  machine; the idle figure is unverified. Dropping the version call (about
  5 ms of `rtk --version`) is the first lever, and is not done here.
- `aval bench context` is on demand and prints bytes and latency per command;
  it has no budget and always exits 0.
- A native filter, if one is ever written, is a third `OutputFilter` adapter
  that passes the same contract.
