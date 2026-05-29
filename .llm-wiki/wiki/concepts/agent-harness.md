---
type: concept
status: active
created: 2026-05-29
---

# Agent Harness

The middle layer of the [[three-layer-architecture]]. An agent harness provides the runtime environment for AI coding agents, including tool execution, session management, and agent loop logic.

## Responsibilities

- **Tool management** — Register, execute, and manage tools (read, write, edit, bash, etc.)
- **Session management** — Create, save, resume, and branch sessions
- **Agent loop** — The main loop: receive model response → execute tools → return results → continue
- **Context management** — Manage the context window, handle compaction
- **Model communication** — Send messages to and receive responses from the [[llm-library]]
- **Extensibility** — Hooks for extensions, skills, prompt templates

## In Pi

Implemented as `@earendil-works/pi-agent-core`.

## In Caloric

Will be implemented as a Go package, currently in planning phase.

## Related

- [[three-layer-architecture]]
- [[llm-library]]
- [[caloric]]
- [[pi-coding-agent]]
