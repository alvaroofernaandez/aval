// aval relay mod for Claude Code. Plumbing only (ADR 0001 amendment): it
// forwards session.compact to `aval relay compact` and applies the answer;
// at turn.complete it asks `aval relay boundary` whether to clear.
// Every decision is in Go. With AVAL_RELAY other than 1 every handler returns
// next(e) and starts no process (ADR 0007). Any error, timeout or non-zero
// exit falls to ladder level 1: Claude Code compacts natively, steered by the
// fixed STEER text. A capsule that cannot be applied falls the same way.
import { newSessionId, envelope, answer, steered, nextPending, measured, boundaryEnvelope, boundaryText, notePrompt, forkNote, noteEnvelope, NOTE_TIMEOUT_MS, measureEnvelope, withCompactionWindow, refusedEnvelope, compactTrigger } from "./logic.js";

const TIMEOUT_MS = 2000;
const MEASURE_MIN_TOKENS = 50000; // payload guard only: below any threshold, send no messages
const NOTIFY_TIMEOUT_MS = 5000; // above aval's own 3 s bound on the notifier
let session = newSessionId(Math.random);
let commitPending = false;
let submitPending = null; // ladder level 3: the prompt of the new session
let clearing = false; // a level 3 clear is waiting in Claude Code's queue
let lastPrompt = ""; // the latest prompt submitted, the request in flight
let ownCompact = false; // compactIfDue's $.session.compact() is pending (#348)

async function relayOn($) {
  return (await $.env.get("AVAL_RELAY")) === "1";
}

async function aval($, args, input, timeoutMs = TIMEOUT_MS) {
  const r = await $.process.run(["aval", "relay", ...args], { stdin: JSON.stringify(input), timeoutMs });
  if (r.exitCode !== 0) throw new Error(`aval relay ${args[0]} exited ${r.exitCode}`);
  return r.stdout ? JSON.parse(r.stdout) : null; // commit and notify print nothing
}

// Subagents and the main session share one session id, one relay chain and
// one commitPending, and the usage the mod reads is the main thread's. An
// event from a subagent carries agentId; it is left to Claude Code, so the
// relay never replaces a subagent's context nor measures it as the main one.
const fromSubagent = (e) => e.agentId !== undefined;

// Turn-boundary trigger: when aval answers relay to a measure, start the
// compaction the session.compact hook then answers. Refused outside an
// interactive session or mid-turn; either leaves the context to Claude Code.
// UNVERIFIED against a live interactive session (spike S1 `plugin`, #65).
// aval journals the measure answer and the window it read; a refused or failed
// compact is reported to aval too, so `aval relay log` shows both (#344).
async function compactIfDue($) {
  let usage = await $.session.usage();
  if (((usage && usage.context && usage.context.tokens) || 0) < MEASURE_MIN_TOKENS) return;
  // context.window is the model's window; the policy needs the compaction window.
  usage = withCompactionWindow(usage, await $.session.usage({ breakdown: "summary" }).catch(() => null));
  const messages = await $.session.messages();
  if (!Array.isArray(messages)) return; // a denied read
  const resp = await aval($, ["compact"], measureEnvelope(messages, usage, session, lastPrompt));
  if (resp && resp.version === 1 && resp.action === "relay") {
    ownCompact = true;
    const work = $.session.compact().then(
      (r) => r && r.skip && reportRefused($, usage, `skipped: ${r.skip}`),
      (err) => reportRefused($, usage, String((err && err.message) || err)),
    ).finally(() => {
      ownCompact = false;
    });
    $.session.waitUntil(work, { label: "aval-relay compact" });
  }
}

// Handoff note: the fork starts before the clear and is never awaited by it.
// It runs under a timeout and reports to `aval relay note` whatever happens;
// a missing, failed or late note leaves the clear exactly as it was. The
// fork is called once, synchronously, so it sees the conversation as it was.
// UNVERIFIED against a live session: `$.model.fork` and its result (#71).
function startNote($, prompt, epoch, tokensAt) {
  if (!$.model || typeof $.model.fork !== "function") return;
  const work = forkNote((p) => $.model.fork({ prompt: p }), prompt)
    .then((result) => aval($, ["note"], noteEnvelope(epoch, tokensAt, result), NOTE_TIMEOUT_MS))
    .catch(() => {});
  if ($.session.waitUntil) $.session.waitUntil(work, { label: "aval-relay note" });
}

// Never throws: a failed report must not hide the refusal's own turn.
async function reportRefused($, usage, reason) {
  try {
    await aval($, ["compact"], refusedEnvelope(usage, session, reason));
  } catch {
    // aval is unreachable: nothing more can be recorded.
  }
}

export const register = (on) => {
  on("session.compact", async ($, e, next) => {
    if (fromSubagent(e) || !(await relayOn($))) return next(e);
    const own = ownCompact && e.trigger === "plugin";
    if (own) ownCompact = false;
    let resp;
    try {
      const usage = await $.session.usage();
      resp = await aval($, ["compact"], envelope({ ...e, trigger: compactTrigger(e.trigger, own) }, usage, session, lastPrompt));
    } catch {
      return next(steered(e, null));
    }
    submitPending = nextPending(submitPending, resp);
    const out = answer(resp, e.messages);
    if (!out) return next(steered(e, resp));
    commitPending = true;
    return out;
  });

  // Remember the request in flight; no process, no decision (ADR 0007).
  on("prompt.submit", async ($, e, next) => {
    if (!fromSubagent(e) && typeof e.text === "string") lastPrompt = e.text;
    return next(e);
  });

  // From turn.complete only (spike #63 S6, autoclear T0): the host refuses a
  // clear from any earlier event. Subagent turns are left alone.
  // Ladder level 3: clear, then open the new session with the capsule. The new
  // session gets a new id, so its relay chain starts again (relay.Chain).
  // Boundary (relay-autoclear T4): when the turn ended on a commit or a
  // finished plan task and the context is big, aval says clear; the capsule
  // reaches the new session through the SessionEnd and SessionStart hooks, and
  // the submitted text only shows the last reply again (a clear wipes it).
  on("turn.complete", async ($, e, next) => {
    if (clearing || fromSubagent(e)) return next(e);
    if (!submitPending && e.reason !== "answer") return next(e);
    clearing = true;
    try {
      if (await relayOn($)) {
        let text = null;
        let noteAsk = null;
        let noteTokens = 0;
        if (!submitPending) {
          const req = boundaryEnvelope(await $.session.messages({ last: 60 }), await $.session.usage());
          if (req) {
            const resp = await aval($, ["boundary"], req);
            text = boundaryText(resp);
            noteAsk = notePrompt(resp);
            noteTokens = req.tokens;
          }
          if (!text) {
            await compactIfDue($); // no clear: the context may still be due
            return next(e); // finally still resets clearing
          }
        }
        // The note is for the session that continues the work: it is stored
        // under that session's id, so its next capsule finds it.
        const nextSession = newSessionId(Math.random);
        if (noteAsk) startNote($, noteAsk, nextSession, noteTokens);
        await $.command.run({ command: "clear" });
        // Read after the clear: compactions that ran while it waited may
        // have left a newer capsule.
        if (submitPending) text = submitPending;
        submitPending = null;
        session = nextSession;
        await $.prompt.submit({ text });
      }
    } catch {
      // A refused clear leaves the session running; a level 3 capsule stays
      // pending for the next turn.complete. A boundary error clears nothing.
    } finally {
      clearing = false;
    }
    return next(e);
  });

  // The first measure after a relay records the tokens the new context holds,
  // then starts the notification without waiting for it (#66): a notifier
  // that hangs or fails never holds the session.
  on("session.measure", async ($, e, next) => {
    if (fromSubagent(e) || !commitPending) return next(e);
    commitPending = false;
    try {
      if (await relayOn($)) {
        const { commit, notify } = measured(session, e);
        await aval($, ["commit"], commit);
        aval($, ["notify"], notify, NOTIFY_TIMEOUT_MS).catch(() => {});
      }
    } catch {
      // A failed commit leaves the journal prepared; the next relay is not affected.
    }
    return next(e);
  });
};
