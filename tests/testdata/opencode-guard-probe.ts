// Drives the guard plugin's tool.execute.before without an OpenCode session:
//   probe <tool> <command> <dir>  -> "allow" | "deny <reason>"
// The import below is rewritten by the test to an absolute path.
import { Guard } from "../../config/opencode/plugin/guard.ts"

const [, , tool, command, dir] = process.argv
const hooks: any = await (Guard as any)({ directory: dir })
try {
  await hooks["tool.execute.before"]({ tool, sessionID: "s1", callID: "c1" }, { args: { command } })
  console.log("allow")
} catch (e: any) {
  console.log("deny " + String(e?.message ?? e))
}
