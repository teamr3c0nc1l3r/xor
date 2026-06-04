---
type: concept
status: draft
layer: agent
parent: xor
---

# xor-agent

**Layer:** Agent Framework — the middle layer of xor's [[three-layer-architecture]].

xor-agent provides the runtime environment for AI coding agents, including the agent loop, tool execution, session management, context compaction, and the extension system.

## Subsystems

| Subsystem | Description | Priority | Status |
|-----------|-------------|----------|--------|
| [[xor-agent-loop]] | Core agent state machine (6 states) | Must-have | Spec |
| [[xor-tool-system]] | Tool interface, 7 built-ins, factory constructors | Must-have | Spec |
| [[xor-tool-system-architecture]] | Deep-dive: tool type system, operations plugin pattern | Should-have | Draft |
| [[xor-session-management]] | JSONL tree sessions, branching, labels | Must-have | Spec |
| [[xor-compaction]] | Auto/manual compaction, structured summaries, file tracking | Must-have | Spec |
| [[xor-skill-system]] | Agent Skills standard, progressive disclosure | Must-have | Spec |
| [[xor-prompt-templates]] | Markdown snippets with positional args | Should-have | Spec |
| [[xor-context-files]] | AGENTS.md/CLAUDE.md directory walk | Must-have | Spec |
| [[xor-file-tracking]] | Cumulative file ops across compactions | Should-have | Spec |
| [[xor-extension-system]] | Go subprocess extensions, JSONL protocol | Must-have | Spec |
| [[xor-plugin-sandbox-provider]] | Sandbox provider extension type, tool routing | Should-have | Draft |
| [[xor-plugin-sandbox-architecture]] | Plugin-based sandbox architecture overview | Should-have | Draft |
| [[xor-default-plugins]] | Shipped plugin collection, lifecycle | Should-have | Draft |
| [[xor-sandbox-integration]] | Legacy embedded gVisor (speculative/future backlog) | Speculative | Speculative |

## References

- [[xor]] — Project entity
- [[xor-llm]] — LLM library layer
- [[xor-cli]] — CLI layer
- [[pi-feature-spec]] — Pi feature audit
