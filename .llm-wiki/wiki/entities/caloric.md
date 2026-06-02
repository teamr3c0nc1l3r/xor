---
type: entity
status: active
created: 2026-05-29
---

# Caloric

**Caloric** is an AI coding agent and framework for building AI coding agents, written in Go. It is heavily inspired by [Pi]([[pi-coding-agent]])'s three-layer architecture.

## Architecture

Caloric follows Pi's concentric three-layer design. Each layer has its own subsystem specs.

### Layer 1: caloric-llm (LLM Library)

| Subsystem | Spec | Priority |
|-----------|------|----------|
| Provider system | [[caloric-llm-provider-system]] | Must-have |
| Model system | [[caloric-llm-model-system]] | Must-have |
| Message types & streaming | [[caloric-llm-message-types]] | Must-have |
| Thinking / reasoning | [[caloric-llm-thinking]] | Should-have |

### Layer 2: caloric-agent (Agent Framework)

| Subsystem | Spec | Priority |
|-----------|------|----------|
| Agent loop | [[caloric-agent-loop]] | Must-have |
| Tool system | [[caloric-tool-system]] | Must-have |
| Session management | [[caloric-session-management]] | Must-have |
| Compaction & summarization | [[caloric-compaction]] | Must-have |
| Skill system | [[caloric-skill-system]] | Must-have |
| Prompt templates | [[caloric-prompt-templates]] | Should-have |
| Context files | [[caloric-context-files]] | Must-have |
| File tracking | [[caloric-file-tracking]] | Should-have |

### Layer 3: caloric-cli (CLI Layer)

| Subsystem | Spec | Priority |
|-----------|------|----------|
| Operation modes | [[caloric-cli-modes]] | Must-have |
| CLI interface | [[caloric-cli-interface]] | Must-have |
| Input editor | [[caloric-editor]] | Must-have |
| Output display | [[caloric-output-display]] | Must-have |
| Configuration | [[caloric-configuration]] | Must-have |
| Theme system | [[caloric-theme-system]] | Should-have |
| Keybindings | [[caloric-keybindings]] | Should-have |
| Message queue | [[caloric-message-queue]] | Should-have |
| Auto-retry | [[caloric-auto-retry]] | Must-have |

## References

- [[pi-coding-agent]] — Primary inspiration
- [[pi-feature-spec]] — Full Pi feature audit
- [[three-layer-architecture]] — Architectural pattern used
- [[InitialThoughts]] — Initial project thoughts
- [[SRC-2026-05-29-005]] — Scout footprint inventory

## Project Location

- **Repository:** `/home/k/Git/Personal/caloric`
- **Status:** Spec phase — 18 subsystem specs drafted

## Project Location

- **Repository:** `/home/k/Git/Personal/caloric`
- **Status:** Initial planning phase
