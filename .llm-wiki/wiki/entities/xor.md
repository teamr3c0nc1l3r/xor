---
type: entity
status: active
created: 2026-05-29
---

# Xor

**Xor** is an AI coding agent and framework for building AI coding agents, written in Go. It is heavily inspired by [Pi]([[pi-coding-agent]])'s three-layer architecture.

## Architecture

Xor follows Pi's concentric three-layer design. Each layer has its own subsystem specs.

### Layer 1: xor-llm (LLM Library)

| Subsystem | Spec | Priority |
|-----------|------|----------|
| Provider system | [[xor-llm-provider-system]] | Must-have |
| Model system | [[xor-llm-model-system]] | Must-have |
| Message types & streaming | [[xor-llm-message-types]] | Must-have |
| Thinking / reasoning | [[xor-llm-thinking]] | Should-have |

### Layer 2: xor-agent (Agent Framework)

| Subsystem | Spec | Priority |
|-----------|------|----------|
| Agent loop | [[xor-agent-loop]] | Must-have |
| Tool system | [[xor-tool-system]] | Must-have |
| Tool system architecture | [[xor-tool-system-architecture]] | Should-have (Draft) |
| Session management | [[xor-session-management]] | Must-have |
| Compaction & summarization | [[xor-compaction]] | Must-have |
| Skill system | [[xor-skill-system]] | Must-have |
| Prompt templates | [[xor-prompt-templates]] | Should-have |
| Context files | [[xor-context-files]] | Must-have |
| File tracking | [[xor-file-tracking]] | Should-have |
| Extension system | [[xor-extension-system]] | Must-have |
| Sandbox integration | [[xor-sandbox-integration]] | Speculative [^1] |
| Plugin sandbox provider | [[xor-plugin-sandbox-provider]] | Should-have (Draft) |
| Default plugins | [[xor-default-plugins]] | Should-have (Draft) |
| Plugin sandbox architecture | [[xor-plugin-sandbox-architecture]] | Should-have (Draft) |

[^1]: **Speculative** subsystems are forward-looking design explorations, deferred from the initial build, and may be revised, split, or dropped based on real-world experience. **Draft** items are Should-have speculative sub-specs — they exist as reference material for future iterations and are not yet ready for implementation.

### Layer 3: xor-cli (CLI Layer)

| Subsystem | Spec | Priority |
|-----------|------|----------|
| Operation modes | [[xor-cli-modes]] | Must-have |
| CLI interface | [[xor-cli-interface]] | Must-have |
| Input editor | [[xor-editor]] | Must-have |
| Output display | [[xor-output-display]] | Must-have |
| Configuration | [[xor-configuration]] | Must-have |
| Profile system | [[xor-profiles]] | Must-have |
| Ship system | [[xor-ship-system]] | Must-have |
| Theme system | [[xor-theme-system]] | Should-have |
| Keybindings | [[xor-keybindings]] | Should-have |
| Message queue | [[xor-message-queue]] | Should-have |
| Auto-retry | [[xor-auto-retry]] | Must-have |

## References

- [[pi-coding-agent]] — Primary inspiration
- [[pi-feature-spec]] — Full Pi feature audit
- [[three-layer-architecture]] — Architectural pattern used
- [[InitialThoughts]] — Initial project thoughts
- [[SRC-2026-05-29-005]] — Scout footprint inventory

## Project Location

- **Repository:** `/home/k/Git/Personal/xor`
- **Status:** Spec phase — 22 subsystem specs drafted
