---
type: source
title: "Extension Context API proxies I/O through agent sandbox"
slug: extension-context-proxy-pattern
status: insight
created: 2026-06-03
updated: 2026-06-03
category: architecture
---
# Extension Context API proxies I/O through agent sandbox
The xor extension system uses a **Context Proxy pattern**: when an extension (e.g., tool-edit) needs to read a file or execute a command, it calls `ctx.ReadFile()` / `ctx.Exec()` from the Extension SDK. These calls are serialized to JSONL `system/*` messages and sent **back to the agent** through the subprocess stdin/stdout channel. The agent routes them through the active SandboxProvider (sandbox-local by default). This means: (1) Extensions have no direct filesystem/exec access — they can't bypass the sandbox. (2) The agent controls all I/O policies (timeouts, truncation, path allowlists). (3) The sandbox provider is swappable at runtime via profile config without changing the tool extensions. This pattern was designed in [[proposal 003]].
*Category: architecture*
---
*Captured: 2026-06-03*
## Related
_Add links to related pages._