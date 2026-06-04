---
type: source
title: "Sandbox providers: compile-time interfaces, not subprocess extensions"
slug: sandbox-provider-not-subprocess-extension
status: insight
created: 2026-06-03
updated: 2026-06-03
category: architecture
---
# Sandbox providers: compile-time interfaces, not subprocess extensions
The sandbox subsystem must NOT use the same subprocess JSONL protocol as tool/hook/command extensions. Routing every `bash` call through agent → subprocess → runsc would add massive latency. Instead, sandbox providers implement a Go interface (`SandboxProvider`) registered at compile time like LLM providers. The Operations pattern from [[xor-tool-system-architecture]] already supports this: `BashOperations.Exec()` delegates to whichever `SandboxProvider` is active, and the agent loop remains sandbox-unaware.

**Key distinction:** tool extensions = subprocess (loose coupling, hot-reload). sandbox providers = Go interface (zero-cost dispatch, tight integration).
*Category: architecture*
---
*Captured: 2026-06-03*
## Related
_Add links to related pages._