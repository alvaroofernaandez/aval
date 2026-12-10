// Run: node --test config/claude/plugins/aval-relay/hooks/logic.test.js
import { test } from "node:test";
import assert from "node:assert/strict";
import { newSessionId, envelope, answer, steered, newSessionPrompt, nextPending, measured, boundaryEnvelope, boundaryText, notePrompt, forkNote, noteEnvelope, measureEnvelope, withCompactionWindow, refusedEnvelope, compactTrigger, STEER, PROTOCOL_VERSION } from "./logic.js";

const messages = [
  { handle: "h1", role: "user", text: "Turn 1", toolUses: [] },
  { handle: "h2", role: "assistant", text: "Answer 1", toolUses: [{ id: "t1" }] },
  { handle: "h3", role: "user", text: "Turn 2", toolUses: [] },
];

test("newSessionId is stable in shape and differs per call", () => {
  let n = 0.1;
  const random = () => (n += 0.1);
  const a = newSessionId(random), b = newSessionId(random);
  assert.match(a, /^relay-[0-9a-z]{8,}$/);
  assert.notEqual(a, b);
});

test("envelope carries the trigger, the exact usage and the messages", () => {
  const got = envelope({ trigger: "auto", messages }, { context: { tokens: 201000, window: 1000000, percent: 20 } }, "relay-abc12345");
  assert.deepEqual(got, {
    version: PROTOCOL_VERSION,
    event: "compact",
    trigger: "auto",
    session_id: "relay-abc12345",
    usage: { tokens: 201000, window: 1000000 },
    messages: [
      { handle: "h1", role: "user", text: "Turn 1", toolUses: [] },
      { handle: "h2", role: "assistant", text: "Answer 1", toolUses: [{ id: "t1" }] },
      { handle: "h3", role: "user", text: "Turn 2", toolUses: [] },
    ],
  });
});

test("envelope survives a missing usage and missing fields", () => {
  const got = envelope({ trigger: "manual", messages: [{ role: "user" }] }, undefined, "relay-abc12345");
  assert.deepEqual(got.usage, { tokens: 0, window: 0 });
  assert.deepEqual(got.messages, [{ handle: "", role: "user", text: "", toolUses: [] }]);
});

test("answer replaces with the capsule and the kept messages, in order", () => {
  const got = answer({ version: 1, action: "replace", capsule: "# capsule", keep: ["h3", "h2"] }, messages);
  assert.deepEqual(got, {
    messages: [
      { role: "user", text: "# capsule", toolUses: [] },
      messages[1],
      messages[2],
    ],
  });
});

test("answer is null for anything but a usable replace", () => {
  for (const r of [
    { version: 1, action: "passthrough", reason: "paused" },
    { version: 2, action: "replace", capsule: "x", keep: [] },
    { version: 1, action: "replace", capsule: "", keep: ["h3"] },
    { version: 1, action: "replace", capsule: "x", keep: ["nope"] },
    null, undefined, "x",
  ]) {
    assert.equal(answer(r, messages), null, JSON.stringify(r));
  }
});

test("no answer from aval steers the native summary with the fixed text", () => {
  const got = steered({ trigger: "auto", messages }, null);
  assert.equal(got.instructions, STEER);
  assert.match(STEER, /first request/);
  assert.deepEqual(got.messages, messages);
});

test("a steer answer passes aval's instructions to the summariser", () => {
  const got = steered({ trigger: "auto", messages }, { version: PROTOCOL_VERSION, action: "steer", instructions: "Keep branch feat/x." });
  assert.equal(got.instructions, "Keep branch feat/x.");
});

test("the person's /compact instructions come first and are kept", () => {
  const got = steered({ trigger: "manual", instructions: "focus on tests", messages }, null);
  assert.equal(got.instructions, "focus on tests\n\n" + STEER);
});

test("a deliberate passthrough leaves the event as it is", () => {
  const e = { trigger: "auto", messages };
  assert.equal(steered(e, { version: PROTOCOL_VERSION, action: "passthrough", reason: "paused" }), e);
});

test("a steer answer of another version is not trusted", () => {
  const e = { trigger: "auto", messages };
  assert.equal(steered(e, { version: 99, action: "steer", instructions: "x" }), e);
});

test("a replace the mod cannot apply steers with the fixed text", () => {
  const resp = { version: PROTOCOL_VERSION, action: "replace", capsule: "C", keep: ["gone"] };
  assert.equal(answer(resp, messages), null);
  assert.equal(steered({ trigger: "auto", messages }, resp).instructions, STEER);
});

const newSession = { version: PROTOCOL_VERSION, action: "new_session", reason: "brake:max_chain", capsule: "# aval relay capsule\nFirst request: x\n" };

test("a new_session answer compacts natively now, steered", () => {
  assert.equal(steered({ trigger: "auto", messages }, newSession).instructions, STEER);
});

test("a new_session answer gives the prompt for the new session", () => {
  assert.equal(newSessionPrompt(newSession), newSession.capsule);
});

test("no prompt for other answers, other versions or no capsule", () => {
  assert.equal(newSessionPrompt(null), null);
  assert.equal(newSessionPrompt({ ...newSession, version: 99 }), null);
  assert.equal(newSessionPrompt({ ...newSession, capsule: "" }), null);
  assert.equal(newSessionPrompt({ version: PROTOCOL_VERSION, action: "replace", capsule: "C", keep: ["h1"] }), null);
});

test("envelope carries the prompt in flight when there is one", () => {
  const got = envelope({ trigger: "auto", messages }, undefined, "relay-abc12345", "GAMMA");
  assert.equal(got.prompt, "GAMMA");
  assert.equal("prompt" in envelope({ trigger: "auto", messages }, undefined, "relay-abc12345"), false);
});

// Found in the T11 sandbox run: the clear waits behind queued input, so more
// compactions answer before it runs. The newest capsule wins, and an answer
// that is not new_session never drops one still to submit.
test("nextPending keeps the newest capsule until it is submitted", () => {
  const newer = { ...newSession, capsule: "# aval relay capsule\nFirst request: y\n" };
  assert.equal(nextPending(null, newSession), newSession.capsule);
  assert.equal(nextPending(newSession.capsule, newer), newer.capsule);
  assert.equal(nextPending(newSession.capsule, { version: PROTOCOL_VERSION, action: "steer", instructions: "x" }), newSession.capsule);
  assert.equal(nextPending(newSession.capsule, null), newSession.capsule);
  assert.equal(nextPending(null, { version: PROTOCOL_VERSION, action: "passthrough" }), null);
});

test("measured gives the commit input, then the notify input", () => {
  const { commit, notify } = measured("s-1", { context: { tokens: 61000 } });
  assert.deepEqual(commit, { version: PROTOCOL_VERSION, session_id: "s-1", tokens: 61000 });
  assert.deepEqual(notify, { version: PROTOCOL_VERSION, session_id: "s-1" });
});

test("measured carries the cache tokens of the first request when the event has them", () => {
  const e = { context: { tokens: 61000 }, usage: { cache_read_input_tokens: 14576, cache_creation_input_tokens: 28051 } };
  const { commit } = measured("s-1", e);
  assert.equal(commit.cache_read_input_tokens, 14576);
  assert.equal(commit.cache_creation_input_tokens, 28051);
});

test("measured survives a measure with no context", () => {
  assert.equal(measured("s-1", {}).commit.tokens, 0);
});

// Boundary clear (relay-autoclear T4): the mod shapes the last turn, Go decides.
const use = (tool, input, extra = {}) => ({ tool_use_id: "u", tool, input, ...extra });
const turnMessages = [
  { role: "user", text: "old prompt", toolUses: [] },
  { role: "assistant", text: "old reply", toolUses: [use("Bash", { command: "git commit -m old" })] },
  { role: "user", text: "Add the retry", toolUses: [] },
  { role: "assistant", text: "Editing.", toolUses: [use("Edit", { file_path: "/w/a.go", old_string: "a", new_string: "b", extra: "dropped" })] },
  { role: "user", text: "", toolUses: [], toolResults: [{ tool_use_id: "u", text: "ok", isError: false }] },
  { role: "assistant", text: "Committed.", toolUses: [use("Bash", { command: "git commit -m x" }, { isError: true })] },
];

test("boundaryEnvelope keeps only the last turn, the reply and the tokens", () => {
  const got = boundaryEnvelope(turnMessages, { context: { tokens: 123456 } });
  assert.equal(got.version, PROTOCOL_VERSION);
  assert.equal(got.tokens, 123456);
  assert.equal(got.turn.reply, "Committed.");
  assert.deepEqual(got.turn.tools, [
    { tool: "Edit", input: { file_path: "/w/a.go", old_string: "a", new_string: "b" } },
    { tool: "Bash", input: { command: "git commit -m x" }, isError: true },
  ]);
});

test("boundaryEnvelope takes an error from the tool result too", () => {
  const msgs = [
    { role: "user", text: "go", toolUses: [] },
    { role: "assistant", text: "", toolUses: [use("Bash", { command: "git commit -m x" })] },
    { role: "user", text: "", toolUses: [], toolResults: [{ tool_use_id: "u", text: "boom", isError: true }] },
  ];
  assert.equal(boundaryEnvelope(msgs, { context: { tokens: 1 } }).turn.tools[0].isError, true);
});

test("boundaryEnvelope caps long edit strings and survives bad input", () => {
  const big = "x".repeat(50000);
  const msgs = [{ role: "assistant", text: "r", toolUses: [use("Write", { file_path: "/w/odd/tasks/p.md", content: big })] }];
  assert.equal(boundaryEnvelope(msgs, { context: { tokens: 1 } }).turn.tools[0].input.content.length, 20000);
  assert.equal(boundaryEnvelope({ deny: "x" }, { context: { tokens: 1 } }), null);
  assert.equal(boundaryEnvelope([], undefined).tokens, 0);
});

test("boundaryText is the text of a clear answer, else null", () => {
  assert.equal(boundaryText({ version: PROTOCOL_VERSION, action: "clear", reason: "commit", text: "T" }), "T");
  assert.equal(boundaryText({ version: PROTOCOL_VERSION, action: "none", reason: "no_signal" }), null);
  assert.equal(boundaryText({ version: PROTOCOL_VERSION, action: "clear", text: "" }), null);
  assert.equal(boundaryText({ version: 99, action: "clear", text: "T" }), null);
  assert.equal(boundaryText(null), null);
});

// The handlers of register.js, driven with a fake runtime. Subagents and the
// main session share one session id, one chain and one commitPending, so an
// event from a subagent (it carries agentId) must reach no aval command and
// change no shared state.
async function harness(env = "1") {
  const { register } = await import("./register.js?" + Math.random());
  const handlers = {};
  register((name, fn) => { handlers[name] = fn; });
  const calls = [];
  const $ = {
    env: { get: async () => env },
    process: { run: async (argv, opt) => { calls.push({ argv, input: JSON.parse(opt.stdin) }); return { exitCode: 0, stdout: "" }; } },
    session: { usage: async () => ({ context: { tokens: 58523, window: 1000000 } }) },
  };
  const next = (e) => ({ passed: e });
  return { handlers, calls, $, next };
}

test("session.compact of a subagent is native: next(e), no process, no commit pending", async () => {
  const { handlers, calls, $, next } = await harness();
  const e = { trigger: "auto", agentId: "a42f782b1c624011f", messages };
  assert.deepEqual(await handlers["session.compact"]($, e, next), { passed: e });
  assert.equal(calls.length, 0);
  await handlers["session.measure"]($, { context: { tokens: 1000 } }, next);
  assert.equal(calls.length, 0, "a subagent compaction must not leave a commit pending");
});

test("session.measure of a subagent leaves the main session's commit pending", async () => {
  const { handlers, calls, $, next } = await harness();
  $.process.run = async (argv, opt) => {
    calls.push({ argv, input: JSON.parse(opt.stdin) });
    const resp = argv[2] === "compact" ? { version: 1, action: "replace", capsule: "cap", keep: ["h3"] } : "";
    return { exitCode: 0, stdout: resp ? JSON.stringify(resp) : "" };
  };
  await handlers["session.compact"]($, { trigger: "auto", messages }, next);
  await handlers["session.measure"]($, { agentId: "sub", context: { tokens: 203875 } }, next);
  assert.equal(calls.filter((c) => c.argv[2] === "commit").length, 0, "a subagent measure committed the main relay");
  await handlers["session.measure"]($, { context: { tokens: 9000 } }, next);
  assert.equal(calls.filter((c) => c.argv[2] === "commit").length, 1);
});

test("prompt.submit of a subagent does not replace the request in flight", async () => {
  const { handlers, calls, $, next } = await harness();
  $.process.run = async (argv, opt) => {
    calls.push({ argv, input: JSON.parse(opt.stdin) });
    return { exitCode: 0, stdout: JSON.stringify({ version: 1, action: "passthrough" }) };
  };
  await handlers["prompt.submit"]($, { text: "main request" }, next);
  await handlers["prompt.submit"]($, { agentId: "sub", text: "subagent task" }, next);
  await handlers["session.compact"]($, { trigger: "auto", messages }, next);
  assert.equal(calls[0].input.prompt, "main request");
});

test("measureEnvelope is a measure event with the exact usage and the messages, no trigger", () => {
  const got = measureEnvelope(messages, { context: { tokens: 210000, window: 1000000 } }, "relay-abc12345", "Turn 2");
  assert.equal(got.event, "measure");
  assert.equal("trigger" in got, false);
  assert.equal(got.version, PROTOCOL_VERSION);
  assert.equal(got.session_id, "relay-abc12345");
  assert.deepEqual(got.usage, { tokens: 210000, window: 1000000 });
  assert.equal(got.messages.length, 3);
  assert.equal(got.prompt, "Turn 2");
});

// turn.complete asks aval whether to compact now (UNVERIFIED against a live
// interactive session: spike S1 `plugin`).
async function triggerHarness(answer, tokens = 210000) {
  const h = await harness();
  h.compacts = 0;
  h.waited = 0;
  h.$.session.usage = async () => ({ context: { tokens, window: 1000000 } });
  h.$.session.messages = async () => messages;
  h.$.session.compact = async () => { h.compacts++; return {}; };
  h.$.session.waitUntil = (p) => { h.waited++; return p; };
  h.$.process.run = async (argv, opt) => {
    h.calls.push({ argv, input: JSON.parse(opt.stdin) });
    return { exitCode: 0, stdout: JSON.stringify(argv[2] === "boundary" ? { version: 1, action: "none" } : answer) };
  };
  return h;
}

test("turn.complete compacts when aval answers relay to a measure", async () => {
  const h = await triggerHarness({ version: 1, action: "relay" });
  const { handlers, calls, $, next } = h;
  const e = { reason: "answer" };
  assert.deepEqual(await handlers["turn.complete"]($, e, next), { passed: e });
  const measure = calls.find((c) => c.input.event === "measure");
  assert.ok(measure, "no measure envelope was sent");
  assert.equal(measure.argv[2], "compact");
  assert.equal(h.compacts, 1);
  assert.equal(h.waited, 1);
});

test("turn.complete does not compact when aval says none, below the payload guard, or for a subagent", async () => {
  for (const [answer, tokens, e] of [
    [{ version: 1, action: "none" }, 210000, { reason: "answer" }],
    [{ version: 1, action: "relay" }, 10000, { reason: "answer" }],
    [{ version: 1, action: "relay" }, 210000, { reason: "answer", agentId: "sub" }],
    [{ version: 1, action: "relay" }, 210000, { reason: "interrupted" }],
  ]) {
    const h = await triggerHarness(answer, tokens);
    const { handlers, $, next } = h;
    await handlers["turn.complete"]($, e, next);
    assert.equal(h.compacts, 0, JSON.stringify([answer, tokens, e]));
  }
});

test("turn.complete passes the event on when compact is refused (headless)", async () => {
  const { handlers, $, next } = await triggerHarness({ version: 1, action: "relay" });
  $.session.compact = async () => { throw new Error("not available in a headless session"); };
  const e = { reason: "answer" };
  assert.deepEqual(await handlers["turn.complete"]($, e, next), { passed: e });
});

// Spike S1 of #321: context.window is the model's window; the compaction
// window is the breakdown's rawMaxTokens.
test("withCompactionWindow takes the window from the breakdown, else keeps the model's", () => {
  const usage = { context: { tokens: 145000, window: 1000000 } };
  const detailed = { context: { window: 1000000, breakdown: { rawMaxTokens: 233000 } } };
  assert.deepEqual(withCompactionWindow(usage, detailed).context, { tokens: 145000, window: 233000 });
  assert.equal(withCompactionWindow(usage, { context: { window: 1000000 } }), usage);
  assert.equal(withCompactionWindow(usage, null), usage);
  assert.equal(withCompactionWindow(usage, { context: { breakdown: { rawMaxTokens: 0 } } }), usage);
});

test("refusedEnvelope is a compact_refused event with the usage and the reason", () => {
  const got = refusedEnvelope({ context: { tokens: 145000, window: 233000 } }, "relay-abc12345", "not between turns");
  assert.deepEqual(got, {
    version: PROTOCOL_VERSION, event: "compact_refused", session_id: "relay-abc12345",
    usage: { tokens: 145000, window: 233000 }, messages: [], reason: "not between turns",
  });
});

test("turn.complete measures against the compaction window", async () => {
  const h = await triggerHarness({ version: 1, action: "relay" });
  h.$.session.usage = async (args) => ({
    context: { tokens: 145000, window: 1000000, ...(args && args.breakdown ? { breakdown: { rawMaxTokens: 233000 } } : {}) },
  });
  await h.handlers["turn.complete"](h.$, { reason: "answer" }, h.next);
  assert.deepEqual(h.calls.find((c) => c.input.event === "measure").input.usage, { tokens: 145000, window: 233000 });
});

test("turn.complete reports a refused compact to aval", async () => {
  const h = await triggerHarness({ version: 1, action: "relay" });
  h.$.session.compact = async () => { throw new Error("rejected while a turn runs"); };
  h.$.session.waitUntil = (p) => p;
  const e = { reason: "answer" };
  assert.deepEqual(await h.handlers["turn.complete"](h.$, e, h.next), { passed: e });
  await new Promise((r) => setImmediate(r));
  const sent = h.calls.find((c) => c.input.event === "compact_refused");
  assert.ok(sent, "the refusal was swallowed");
  assert.match(sent.input.reason, /rejected while a turn runs/);
});

test("turn.complete reports a compact the host skipped", async () => {
  const h = await triggerHarness({ version: 1, action: "relay" });
  h.$.session.compact = async () => ({ skip: "a hook vetoed it" });
  await h.handlers["turn.complete"](h.$, { reason: "answer" }, h.next);
  await new Promise((r) => setImmediate(r));
  assert.match(h.calls.find((c) => c.input.event === "compact_refused").input.reason, /a hook vetoed it/);
});

test("with AVAL_RELAY off turn.complete starts no process and passes the event on", async () => {
  const h = await triggerHarness({ version: 1, action: "relay" });
  h.$.env.get = async () => "0";
  const e = { reason: "answer" };
  assert.deepEqual(await h.handlers["turn.complete"](h.$, e, h.next), { passed: e });
  assert.equal(h.calls.length, 0);
  assert.equal(h.compacts, 0);
});

test("compactTrigger marks only the mod's own plugin compaction", () => {
  assert.equal(compactTrigger("plugin", true), "relay");
  assert.equal(compactTrigger("plugin", false), "plugin");
  for (const t of ["auto", "manual", "precompute"]) assert.equal(compactTrigger(t, true), t);
});

// Handoff note (issue #71): the fork never delays the clear.
test("notePrompt is the instruction of a clear answer, else null", () => {
  assert.equal(notePrompt({ version: 1, action: "clear", text: "T", note_prompt: "write it" }), "write it");
  assert.equal(notePrompt({ version: 1, action: "clear", text: "T" }), null);
  assert.equal(notePrompt({ version: 1, action: "none", note_prompt: "write it" }), null);
  assert.equal(notePrompt({ version: 2, action: "clear", note_prompt: "write it" }), null);
  assert.equal(notePrompt(null), null);
});

function fakeTimers() {
  const t = { fns: [], cleared: 0 };
  t.setTimer = (fn) => t.fns.push(fn);
  t.clearTimer = () => { t.cleared++; };
  return t;
}

test("forkNote reports the text, the cost, the cache tokens and the latency", async () => {
  let clock = 1000;
  const timers = fakeTimers();
  const fork = async (prompt) => {
    assert.equal(prompt, "write it");
    clock += 3100;
    return { text: "next: run the tests", cost: { usd: 0.042 }, usage: { cache_read_input_tokens: 118000, cache_creation_input_tokens: 2000 } };
  };
  const got = await forkNote(fork, "write it", { now: () => clock, setTimer: timers.setTimer, clearTimer: timers.clearTimer });
  assert.deepEqual(got, { text: "next: run the tests", cost_usd: 0.042, cache_read_input_tokens: 118000, cache_creation_input_tokens: 2000, latency_ms: 3100 });
  assert.equal(timers.cleared, 1, "the timeout timer must be cleared");
});

test("forkNote gives up when the fork blocks and when it fails", async () => {
  const timers = fakeTimers();
  const blocked = forkNote(() => new Promise(() => {}), "p", { setTimer: timers.setTimer, clearTimer: timers.clearTimer, timeoutMs: 5 });
  await new Promise((resolve) => setImmediate(resolve));
  timers.fns[0]();
  assert.equal((await blocked).error, "timeout");
  const failed = await forkNote(async () => { throw new Error("fork refused"); }, "p", { setTimer: fakeTimers().setTimer, clearTimer: () => {} });
  assert.equal(failed.error, "fork refused");
});

// `$.model.fork` resolves `isAnswered: false` with a `reason` instead of rejecting.
test("forkNote reports an unanswered fork as an error", async () => {
  const got = await forkNote(async () => ({ isAnswered: false, reason: "nothing-to-fork", usage: {} }), "p", { now: () => 0, setTimer: fakeTimers().setTimer, clearTimer: () => {} });
  assert.deepEqual(got, { error: "nothing-to-fork", latency_ms: 0 });
});

test("noteEnvelope names the epoch and the tokens the fork started at", () => {
  const got = noteEnvelope("relay-a", 120000, { text: "t", latency_ms: 5 });
  assert.deepEqual(got, { version: PROTOCOL_VERSION, session_id: "relay-a", tokens_at: 120000, text: "t", latency_ms: 5 });
});

async function noteHarness(fork, answer = { version: 1, action: "clear", reason: "commit", text: "T", note_prompt: "write it" }) {
  const h = await harness();
  h.forks = [];
  h.cleared = 0;
  h.submitted = [];
  h.$.session.messages = async () => [
    { role: "user", text: "go", toolUses: [] },
    { role: "assistant", text: "Committed.", toolUses: [{ tool: "Bash", input: { command: "git commit -m x" } }] },
  ];
  h.$.session.usage = async () => ({ context: { tokens: 150000, window: 233000 } });
  h.$.session.waitUntil = (p) => p;
  h.$.command = { run: async () => { h.cleared++; } };
  h.$.prompt = { submit: async (p) => { h.submitted.push(p.text); } };
  if (fork) h.$.model = { fork: (arg) => { h.forks.push(arg); return fork(arg); } };
  h.$.process.run = async (argv, opt) => {
    h.calls.push({ argv, input: JSON.parse(opt.stdin) });
    return { exitCode: 0, stdout: argv[2] === "boundary" ? JSON.stringify(answer) : "" };
  };
  return h;
}

// A handler that waits on the fork would hang here, so the race fails the test.
async function finishes(p) {
  const guard = new Promise((resolve) => setTimeout(() => resolve("hung"), 1000));
  return Promise.race([p, guard]);
}

test("turn.complete clears while a blocking fork is still running", async () => {
  const h = await noteHarness(() => new Promise(() => {}));
  const e = { reason: "answer" };
  assert.deepEqual(await finishes(h.handlers["turn.complete"](h.$, e, h.next)), { passed: e });
  assert.equal(h.forks.length, 1);
  assert.equal(h.cleared, 1);
  assert.deepEqual(h.submitted, ["T"]);
  assert.equal(h.calls.filter((c) => c.argv[2] === "note").length, 0, "no note was reported yet");
});

test("turn.complete clears when the fork fails, and the failure is reported", async () => {
  const h = await noteHarness(async () => { throw new Error("fork refused"); });
  assert.deepEqual(await finishes(h.handlers["turn.complete"](h.$, { reason: "answer" }, h.next)), { passed: { reason: "answer" } });
  assert.equal(h.cleared, 1);
  await new Promise((resolve) => setImmediate(resolve));
  const note = h.calls.find((c) => c.argv[2] === "note");
  assert.ok(note, "the failed fork was not reported");
  assert.equal(note.input.error, "fork refused");
  assert.equal(note.input.tokens_at, 150000);
});

test("turn.complete reports a finished note under the epoch it was asked in", async () => {
  const h = await noteHarness(async () => ({ text: "next step" }));
  await h.handlers["turn.complete"](h.$, { reason: "answer" }, h.next);
  await new Promise((resolve) => setImmediate(resolve));
  const note = h.calls.find((c) => c.argv[2] === "note");
  assert.equal(note.input.text, "next step");
  assert.match(note.input.session_id, /^relay-/);
});

test("turn.complete asks for no note without a note prompt", async () => {
  const noPrompt = await noteHarness(async () => ({ text: "x" }), { version: 1, action: "clear", text: "T" });
  await noPrompt.handlers["turn.complete"](noPrompt.$, { reason: "answer" }, noPrompt.next);
  assert.equal(noPrompt.forks.length, 0);
  assert.equal(noPrompt.cleared, 1);
});
