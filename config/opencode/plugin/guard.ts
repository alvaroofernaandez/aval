import type { Plugin } from "@opencode-ai/plugin"
import { spawnSync } from "node:child_process"
import { existsSync } from "node:fs"
import { join } from "node:path"
import { homedir } from "node:os"

/**
 * The OpenCode half of `aval hook guard` (internal/agent/guard).
 *
 * Before every bash call this asks the same aval binary, with the same
 * PreToolUse payload Claude Code sends, so both agents share one rule set, one
 * allow-list (guard.allow) and the temp-dir rule for rm. There is no rule
 * logic here. A deny becomes a thrown error, which is upstream's documented
 * way to block a tool call.
 *
 * FAIL-OPEN: no binary, a timeout, odd output or any error means "allow".
 */

function avalBin(): string {
  const local = join(process.env.HOME || homedir(), ".local", "bin", "aval")
  return existsSync(local) ? local : "aval"
}

/** null = allowed; otherwise the reason to block (a deny, or an ask the plugin cannot raise). */
export function denyReason(cwd: string, command: string): string | null {
  try {
    const payload = JSON.stringify({ agent: "opencode", cwd, tool_name: "Bash", tool_input: { command } })
    const r = spawnSync(avalBin(), ["hook", "guard"], { input: payload, encoding: "utf8", timeout: 5000 })
    if (r.status !== 0 || !r.stdout) return null
    const out = JSON.parse(r.stdout)?.hookSpecificOutput
    if (out?.permissionDecision === "deny") return String(out.permissionDecisionReason)
    // A tool.execute.before plugin can only throw or pass; it cannot ask the
    // user. An ask level therefore blocks here, and says why.
    if (out?.permissionDecision === "ask") {
      return String(out.permissionDecisionReason) + " This policy level is ask, which OpenCode plugins cannot show, so the command is blocked."
    }
    return null
  } catch {
    return null
  }
}

export const Guard: Plugin = async ({ directory }: any) => {
  return {
    "tool.execute.before": async (input: any, output: any) => {
      if (input?.tool !== "bash") return
      const command = output?.args?.command
      if (typeof command !== "string" || command === "") return
      const reason = denyReason(directory || process.cwd(), command)
      if (reason) throw new Error(reason)
    },
  }
}
