<!-- Generated: go test ./cmd/aval -run AgentsMatrixDoc -update. Do not edit by hand. -->

# Agent support matrix

What each runtime adapter of the single model supports. `full` means the element is rendered as is; `partial` means it is rendered with losses, and every loss is reported as a warning when aval renders; `unsupported` means it is not rendered and each element is reported. `aval agents matrix` prints the same table.

| adapter | rules | skills | commands | agents | hooks | permissions | mcp |
| --- | --- | --- | --- | --- | --- | --- | --- |
| claude-code | full | full | full | full | full | full | partial |
| codex | full | full | partial | partial | partial | unsupported | full |
| gemini | full | full | partial | partial | partial | unsupported | full |
| opencode | full | full | partial | partial | unsupported | unsupported | full |
| pi | full | full | partial | unsupported | unsupported | unsupported | full |

### claude-code

Checked: verified: the format `aval sync` writes today, pinned by the sync tests

- mcp: denied servers only; allowed servers are installed with `claude mcp add`

### codex

Checked: verified against codex-cli 0.155.1: `codex mcp list` reads the rendered config.toml

- agents: role files keep name, description and instructions; model and skills are dropped
- commands: Codex has no custom prompts in this version; commands become skills
- hooks: only the events Codex has (PreToolUse, PostToolUse, SessionStart, UserPromptSubmit, Stop, PermissionRequest)
- permissions: Codex uses a sandbox mode and exec rules; aval does not generate them

### gemini

Checked: verified against gemini 0.34.0 (installed package: settings, commands, hooks); never run logged in

- agents: rendered but inert: Gemini loads them only with experimental.enableAgents, which runs subagents in YOLO mode, so aval leaves it off
- commands: TOML prompts; only description and prompt are read, $ARGUMENTS becomes {{args}}
- hooks: events and tool names are renamed; a Claude Code event Gemini lacks is reported
- permissions: Gemini uses a policy engine; aval does not generate policies

### opencode

Checked: UNVERIFIED: the OpenCode CLI is not installed here; built from its documented format and the repo's opencode.json

- agents: rendered as subagents; model and skills are dropped
- commands: only description is carried over
- hooks: OpenCode hooks are TypeScript plugins; aval does not generate them
- permissions: OpenCode has its own permission map; aval does not generate it

### pi

Checked: documented Pi agent-directory format, pinned by the adapter tests

- agents: Pi has no subagent definitions
- commands: rendered as prompts; only the front matter Pi reads is kept
- hooks: Pi hooks exist only as TypeScript extensions
- permissions: Pi has no permission model
